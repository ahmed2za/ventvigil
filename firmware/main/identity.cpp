#include "identity.hpp"

#include <memory>
#include <optional>
#include <vector>

#include "cJSON.h"
#include "esp_crt_bundle.h"
#include "esp_http_client.h"
#include "esp_log.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "mbedtls/pk.h"
#include "mbedtls/x509_csr.h"
#include "psa/crypto.h"
#include "settings.hpp"

namespace {

constexpr char kTag[] = "identity";

using Json = std::unique_ptr<cJSON, decltype(&cJSON_Delete)>;

struct KeyAndRequest {
    std::string key;
    std::string csr;
};

std::optional<KeyAndRequest> make_key() {
    psa_key_attributes_t attributes = PSA_KEY_ATTRIBUTES_INIT;
    psa_set_key_type(&attributes, PSA_KEY_TYPE_ECC_KEY_PAIR(PSA_ECC_FAMILY_SECP_R1));
    psa_set_key_bits(&attributes, 256);
    psa_set_key_algorithm(&attributes, PSA_ALG_ECDSA(PSA_ALG_ANY_HASH));
    psa_set_key_usage_flags(&attributes, PSA_KEY_USAGE_SIGN_HASH | PSA_KEY_USAGE_SIGN_MESSAGE | PSA_KEY_USAGE_EXPORT);

    psa_key_id_t id = PSA_KEY_ID_NULL;
    if (const psa_status_t status = psa_generate_key(&attributes, &id); status != PSA_SUCCESS) {
        ESP_LOGE(kTag, "psa_generate_key: %d", static_cast<int>(status));
        return std::nullopt;
    }
    mbedtls_pk_context pk;
    mbedtls_pk_init(&pk);
    mbedtls_x509write_csr request;
    mbedtls_x509write_csr_init(&request);
    mbedtls_x509write_csr_set_md_alg(&request, MBEDTLS_MD_SHA256);

    std::vector<unsigned char> key(1024);
    std::vector<unsigned char> csr(1024);
    // The library wants a subject. The backend replaces it.
    int err = mbedtls_pk_copy_from_psa(id, &pk);
    if (err == 0) {
        mbedtls_x509write_csr_set_key(&request, &pk);
        err = mbedtls_x509write_csr_set_subject_name(&request, "CN=device");
    }
    if (err == 0) {
        err = mbedtls_pk_write_key_pem(&pk, key.data(), key.size());
    }
    if (err == 0) {
        err = mbedtls_x509write_csr_pem(&request, csr.data(), csr.size());
    }
    mbedtls_x509write_csr_free(&request);
    mbedtls_pk_free(&pk);
    psa_destroy_key(id);
    if (err != 0) {
        ESP_LOGE(kTag, "certificate request: -0x%04x", -err);
        return std::nullopt;
    }
    return KeyAndRequest{reinterpret_cast<char*>(key.data()), reinterpret_cast<char*>(csr.data())};
}

// Posts JSON and returns the body of a 201.
std::optional<std::string> post(const std::string& url, const std::string& body) {
    esp_http_client_config_t config = {};
    config.url = url.c_str();
    config.method = HTTP_METHOD_POST;
    config.timeout_ms = 10000;
    config.crt_bundle_attach = esp_crt_bundle_attach;
    const std::unique_ptr<esp_http_client, decltype(&esp_http_client_cleanup)> client(esp_http_client_init(&config),
                                                                                      esp_http_client_cleanup);
    if (!client) {
        return std::nullopt;
    }
    esp_http_client_set_header(client.get(), "Content-Type", "application/json");
    const int size = static_cast<int>(body.size());
    if (esp_http_client_open(client.get(), size) != ESP_OK ||
        esp_http_client_write(client.get(), body.data(), size) != size ||
        esp_http_client_fetch_headers(client.get()) < 0) {
        ESP_LOGW(kTag, "cannot reach %s", url.c_str());
        return std::nullopt;
    }
    if (const int status = esp_http_client_get_status_code(client.get()); status != 201) {
        ESP_LOGE(kTag, "enrolment refused with status %d", status);
        return std::nullopt;
    }
    std::string answer(8192, '\0');
    const int n = esp_http_client_read_response(client.get(), answer.data(), static_cast<int>(answer.size()));
    if (n <= 0) {
        return std::nullopt;
    }
    answer.resize(static_cast<size_t>(n));
    return answer;
}

std::string text(const cJSON* json, const char* name) {
    const char* value = cJSON_GetStringValue(cJSON_GetObjectItem(json, name));
    return value ? value : "";
}

std::optional<Identity> enrol(const std::string& device_id, const std::string& code) {
    const auto made = make_key();
    if (!made) {
        return std::nullopt;
    }
    const Json body(cJSON_CreateObject(), cJSON_Delete);
    cJSON_AddStringToObject(body.get(), "code", code.c_str());
    cJSON_AddStringToObject(body.get(), "csr", made->csr.c_str());
    const std::unique_ptr<char, decltype(&cJSON_free)> sent(cJSON_PrintUnformatted(body.get()), cJSON_free);
    const auto answer = post(setting("api") + "/api/v1/devices/" + device_id + "/certificate", sent.get());
    if (!answer) {
        return std::nullopt;
    }
    const Json json(cJSON_ParseWithLength(answer->data(), answer->size()), cJSON_Delete);
    Identity identity{text(json.get(), "certificate"), made->key, text(json.get(), "ca")};
    if (identity.certificate.empty() || identity.ca.empty()) {
        ESP_LOGE(kTag, "the answer holds no certificate");
        return std::nullopt;
    }
    return identity;
}

}  // namespace

Identity identity_get(const std::string& device_id) {
    for (;; vTaskDelay(pdMS_TO_TICKS(30000))) {
        if (const std::string code = setting("code"); !code.empty()) {
            if (const auto fresh = enrol(device_id, code)) {
                save_setting("key", fresh->key);
                save_setting("ca", fresh->ca);
                save_setting("certificate", fresh->certificate);
                erase_setting("code");
                ESP_LOGI(kTag, "enrolled as %s", device_id.c_str());
            }
        }
        const Identity stored{setting("certificate"), setting("key"), setting("ca")};
        if (!stored.certificate.empty()) {
            return stored;
        }
        ESP_LOGW(kTag, "no certificate yet, trying again in 30 s");
    }
}
