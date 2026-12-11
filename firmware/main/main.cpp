#include <sys/time.h>

#include <array>
#include <atomic>
#include <ctime>
#include <mutex>

#include "core/outbox.hpp"
#include "core/reading.hpp"
#include "esp_app_desc.h"
#include "esp_check.h"
#include "esp_log.h"
#include "esp_mac.h"
#include "esp_netif_sntp.h"
#include "esp_system.h"
#include "esp_timer.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "identity.hpp"
#include "mqtt_client.h"
#include "network.hpp"
#include "nvs_flash.h"
#include "sdkconfig.h"
#include "sensors.hpp"
#include "settings.hpp"
#include "update.hpp"

namespace {

constexpr char kTag[] = "ventvigil";
constexpr uint32_t kWarmUpS = 60;
// shortcut: 8 hours at 30 s, in RAM, so a reboot during an outage loses them;
// move it to flash if outages turn out to outlast the power.
constexpr size_t kOutboxSize = 1000;

std::mutex outbox_lock;
vv::Outbox outbox(kOutboxSize);
std::atomic<bool> connected;
TaskHandle_t sender;
std::string topic;

uint32_t uptime_s() { return static_cast<uint32_t>(esp_timer_get_time() / 1000000); }

int64_t now_ms() {
    timeval tv = {};
    gettimeofday(&tv, nullptr);
    return static_cast<int64_t>(tv.tv_sec) * 1000 + tv.tv_usec / 1000;
}

const char* reset_reason() {
    switch (esp_reset_reason()) {
        case ESP_RST_POWERON:
            return "poweron";
        case ESP_RST_SW:
            return "software";
        case ESP_RST_PANIC:
            return "panic";
        case ESP_RST_INT_WDT:
        case ESP_RST_TASK_WDT:
        case ESP_RST_WDT:
            return "watchdog";
        case ESP_RST_BROWNOUT:
            return "brownout";
        default:
            return "other";
    }
}

void on_mqtt(void*, esp_event_base_t, int32_t id, void* data) {
    switch (id) {
        case MQTT_EVENT_CONNECTED:
            ESP_LOGI(kTag, "connected to the broker");
            connected = true;
            break;
        case MQTT_EVENT_DISCONNECTED:
            connected = false;
            break;
        case MQTT_EVENT_PUBLISHED:
            xTaskNotify(sender, static_cast<uint32_t>(static_cast<esp_mqtt_event_handle_t>(data)->msg_id),
                        eSetValueWithOverwrite);
            break;
        default:
            break;
    }
}

// Sends one reading at a time and waits for the broker to confirm it, so they
// arrive in order and none is dropped early. A repeat is harmless.
void send_task(void* arg) {
    const auto client = static_cast<esp_mqtt_client_handle_t>(arg);
    for (;;) {
        std::optional<vv::Reading> next;
        size_t waiting = 0;
        {
            const std::lock_guard lock(outbox_lock);
            next = outbox.oldest();
            waiting = outbox.size();
        }
        if (!next || !connected) {
            vTaskDelay(pdMS_TO_TICKS(200));
            continue;
        }
        const vv::Health health{
            esp_app_get_description()->version, uptime_s(), esp_get_free_heap_size(), network_rssi(), reset_reason(),
            static_cast<uint32_t>(waiting - 1)};
        const std::string body = vv::encode(*next, health);
        xTaskNotifyStateClear(nullptr);
        const int id = esp_mqtt_client_publish(client, topic.c_str(), body.data(), static_cast<int>(body.size()), 1, 0);
        uint32_t confirmed = 0;
        if (id > 0 && xTaskNotifyWait(0, 0, &confirmed, pdMS_TO_TICKS(10000)) == pdTRUE &&
            confirmed == static_cast<uint32_t>(id)) {
            ESP_LOGI(kTag, "reading %llu confirmed", static_cast<unsigned long long>(next->seq));
            update_confirm();
            const std::lock_guard lock(outbox_lock);
            outbox.confirm(next->seq);
        } else if (id <= 0) {
            vTaskDelay(pdMS_TO_TICKS(1000));
        }
    }
}

void start_mqtt(const Identity& identity) {
    const std::string broker = setting("broker");
    esp_mqtt_client_config_t config = {};
    config.broker.address.uri = broker.c_str();
    config.broker.verification.certificate = identity.ca.c_str();
    config.credentials.authentication.certificate = identity.certificate.c_str();
    config.credentials.authentication.key = identity.key.c_str();
    const esp_mqtt_client_handle_t client = esp_mqtt_client_init(&config);
    configASSERT(client);
    configASSERT(xTaskCreate(send_task, "send", 4096, client, 5, &sender) == pdPASS);
    ESP_ERROR_CHECK(esp_mqtt_client_register_event(client, MQTT_EVENT_ANY, on_mqtt, nullptr));
    ESP_ERROR_CHECK(esp_mqtt_client_start(client));
}

void sync_clock() {
    const esp_sntp_config_t config = ESP_NETIF_SNTP_DEFAULT_CONFIG("pool.ntp.org");
    ESP_ERROR_CHECK(esp_netif_sntp_init(&config));
    while (esp_netif_sntp_sync_wait(pdMS_TO_TICKS(10000)) != ESP_OK) {
        ESP_LOGW(kTag, "waiting for the time");
    }
}

}  // namespace

extern "C" void app_main() {
    update_watch();
    ESP_ERROR_CHECK(nvs_flash_init());
    std::array<uint8_t, 6> mac{};
    ESP_ERROR_CHECK(esp_read_mac(mac.data(), ESP_MAC_WIFI_STA));
    const std::string id = vv::device_id(mac);
    ESP_LOGI(kTag, "device %s", id.c_str());
    topic = "devices/" + id + "/readings";

    sensors_start();
    network_start();
    sync_clock();
    static Identity identity;
    identity = identity_get(id);
    start_mqtt(identity);
    update_start(id);

    uint64_t seq = 0;
    for (TickType_t wake = xTaskGetTickCount();;
         xTaskDelayUntil(&wake, pdMS_TO_TICKS(CONFIG_VENTVIGIL_INTERVAL_S * 1000))) {
        const auto values = sensors_read();
        if (!values) {
            continue;
        }
        if (!vv::in_range(*values)) {
            ESP_LOGW(kTag, "sensor out of range, reading skipped");
            continue;
        }
        const int64_t at = now_ms();
        seq = vv::next_seq(seq, at);
        const std::lock_guard lock(outbox_lock);
        outbox.push({seq, at, *values, uptime_s() < kWarmUpS});
    }
}
