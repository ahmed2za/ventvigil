#include "settings.hpp"

#include "esp_check.h"
#include "nvs_handle.hpp"

namespace {

std::unique_ptr<nvs::NVSHandle> open() {
    esp_err_t err = ESP_OK;
    auto handle = nvs::open_nvs_handle("ventvigil", NVS_READWRITE, &err);
    ESP_ERROR_CHECK(err);
    return handle;
}

}  // namespace

std::string setting(const char* key) {
    auto nvs = open();
    size_t size = 0;  // with the closing zero
    if (nvs->get_item_size(nvs::ItemType::SZ, key, size) != ESP_OK || size == 0) {
        return {};
    }
    std::string value(size, '\0');
    ESP_ERROR_CHECK(nvs->get_string(key, value.data(), size));
    value.pop_back();
    return value;
}

void save_setting(const char* key, const std::string& value) {
    auto nvs = open();
    ESP_ERROR_CHECK(nvs->set_string(key, value.c_str()));
    ESP_ERROR_CHECK(nvs->commit());
}

void erase_setting(const char* key) {
    auto nvs = open();
    ESP_ERROR_CHECK(nvs->erase_item(key));
    ESP_ERROR_CHECK(nvs->commit());
}
