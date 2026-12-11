#include "update.hpp"

#include <atomic>
#include <memory>
#include <vector>

#include "cJSON.h"
#include "core/version.hpp"
#include "esp_app_desc.h"
#include "esp_check.h"
#include "esp_crt_bundle.h"
#include "esp_http_client.h"
#include "esp_log.h"
#include "esp_ota_ops.h"
#include "esp_system.h"
#include "esp_timer.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "sdkconfig.h"
#include "settings.hpp"

namespace {

constexpr char kTag[] = "update";

std::atomic<bool> on_trial;
esp_timer_handle_t deadline;
std::string offer_path;

using Client = std::unique_ptr<esp_http_client, decltype(&esp_http_client_cleanup)>;

// Opens a GET and reads the headers. Nothing unless the answer is a 200.
Client get(const std::string& url) {
    esp_http_client_config_t config = {};
    config.url = url.c_str();
    config.timeout_ms = 10000;
    config.crt_bundle_attach = esp_crt_bundle_attach;
    Client client(esp_http_client_init(&config), esp_http_client_cleanup);
    if (client && (esp_http_client_open(client.get(), 0) != ESP_OK || esp_http_client_fetch_headers(client.get()) < 0 ||
                   esp_http_client_get_status_code(client.get()) != 200)) {
        client.reset();
    }
    return client;
}

struct Offer {
    std::string version;
    std::string path;
};

Offer ask() {
    const Client client = get(setting("api") + offer_path);
    std::string body(512, '\0');
    const int n = client ? esp_http_client_read_response(client.get(), body.data(), static_cast<int>(body.size())) : 0;
    if (n <= 0) {
        return {};
    }
    const std::unique_ptr<cJSON, decltype(&cJSON_Delete)> json(
        cJSON_ParseWithLength(body.data(), static_cast<size_t>(n)), cJSON_Delete);
    const char* version = cJSON_GetStringValue(cJSON_GetObjectItem(json.get(), "version"));
    const char* path = cJSON_GetStringValue(cJSON_GetObjectItem(json.get(), "path"));
    return version && path ? Offer{version, path} : Offer{};
}

std::string version_in(const esp_partition_t* partition) {
    esp_app_desc_t about = {};
    return partition && esp_ota_get_partition_description(partition, &about) == ESP_OK ? about.version : "";
}

bool newer(const std::string& version) {
    // A program that failed its trial here would only fail again.
    return vv::newer(version, esp_app_get_description()->version) &&
           version != version_in(esp_ota_get_last_invalid_partition());
}

// Writes the image to the spare partition. esp_ota_end checks the signature.
bool write(esp_http_client_handle_t client, const esp_partition_t* spare) {
    esp_ota_handle_t ota = 0;
    if (const esp_err_t err = esp_ota_begin(spare, OTA_WITH_SEQUENTIAL_WRITES, &ota); err != ESP_OK) {
        ESP_LOGE(kTag, "cannot write: %s", esp_err_to_name(err));
        return false;
    }
    std::vector<char> chunk(4096);
    int n = 0;
    while ((n = esp_http_client_read(client, chunk.data(), static_cast<int>(chunk.size()))) > 0) {
        if (esp_ota_write(ota, chunk.data(), static_cast<size_t>(n)) != ESP_OK) {
            n = -1;
            break;
        }
    }
    if (n < 0 || !esp_http_client_is_complete_data_received(client)) {
        ESP_LOGW(kTag, "the download broke off");
        esp_ota_abort(ota);
        return false;
    }
    const esp_err_t err = esp_ota_end(ota);
    if (err != ESP_OK) {
        ESP_LOGE(kTag, "image refused: %s", esp_err_to_name(err));
    }
    return err == ESP_OK;
}

void install(const Offer& offer) {
    ESP_LOGI(kTag, "downloading %s", offer.version.c_str());
    const Client client = get(setting("api") + offer.path);
    const esp_partition_t* spare = esp_ota_get_next_update_partition(nullptr);
    if (!client || !write(client.get(), spare)) {
        return;
    }
    // The offer is not signed, the version inside the image is.
    if (!newer(version_in(spare))) {
        ESP_LOGE(kTag, "image refused: it is not newer");
        return;
    }
    if (const esp_err_t err = esp_ota_set_boot_partition(spare); err != ESP_OK) {
        ESP_LOGE(kTag, "image refused: %s", esp_err_to_name(err));
        return;
    }
    ESP_LOGI(kTag, "restarting into %s", offer.version.c_str());
    esp_restart();
}

void check_task(void*) {
    for (;; vTaskDelay(pdMS_TO_TICKS(CONFIG_VENTVIGIL_UPDATE_CHECK_S * 1000))) {
        if (on_trial) {
            continue;
        }
        if (const Offer offer = ask(); newer(offer.version)) {
            install(offer);
        }
    }
}

}  // namespace

void update_watch() {
    esp_ota_img_states_t state = ESP_OTA_IMG_UNDEFINED;
    esp_ota_get_state_partition(esp_ota_get_running_partition(), &state);
    if (state != ESP_OTA_IMG_PENDING_VERIFY) {
        return;
    }
    on_trial = true;
    ESP_LOGI(kTag, "version %s is on trial", esp_app_get_description()->version);
    esp_timer_create_args_t timer = {};
    timer.callback = [](void*) {
        ESP_LOGE(kTag, "trial failed, going back");
        esp_ota_mark_app_invalid_rollback_and_reboot();
    };
    timer.name = "trial";
    ESP_ERROR_CHECK(esp_timer_create(&timer, &deadline));
    ESP_ERROR_CHECK(esp_timer_start_once(deadline, CONFIG_VENTVIGIL_TRIAL_S * 1000000ULL));
}

void update_confirm() {
    if (on_trial.exchange(false)) {
        esp_timer_stop(deadline);
        ESP_ERROR_CHECK(esp_ota_mark_app_valid_cancel_rollback());
        ESP_LOGI(kTag, "version %s works", esp_app_get_description()->version);
    }
}

void update_start(const std::string& device_id) {
    offer_path = "/api/v1/devices/" + device_id + "/update";
    configASSERT(xTaskCreate(check_task, "update", 8192, nullptr, 3, nullptr) == pdPASS);
}
