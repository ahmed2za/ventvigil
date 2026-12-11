#include "sensors.hpp"

#include "sdkconfig.h"

#if CONFIG_VENTVIGIL_QEMU

#include "esp_random.h"

void sensors_start() {}

std::optional<vv::Measurement> sensors_read() {
#if CONFIG_VENTVIGIL_QEMU_NO_READINGS
    return std::nullopt;
#endif
    const auto around = [](float middle, float spread) {
        return middle + spread * (static_cast<float>(esp_random()) / static_cast<float>(UINT32_MAX) * 2 - 1);
    };
    return vv::Measurement{around(650, 30), around(6, 1), around(22, 0.3F), around(45, 1)};
}

#else

#include "core/sensors.hpp"
#include "driver/i2c_master.h"
#include "driver/uart.h"
#include "esp_check.h"
#include "esp_log.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"

namespace {

constexpr char kTag[] = "sensors";
constexpr uint8_t kScdAddress = 0x62;
constexpr uint8_t kScdStart[] = {0x21, 0xb1};
constexpr uint8_t kScdRead[] = {0xec, 0x05};
constexpr int kI2cTimeoutMs = 100;
constexpr uart_port_t kPmsPort = UART_NUM_2;

i2c_master_dev_handle_t scd41;

}  // namespace

void sensors_start() {
    i2c_master_bus_config_t bus = {};
    bus.i2c_port = I2C_NUM_0;
    bus.sda_io_num = static_cast<gpio_num_t>(CONFIG_VENTVIGIL_I2C_SDA);
    bus.scl_io_num = static_cast<gpio_num_t>(CONFIG_VENTVIGIL_I2C_SCL);
    bus.clk_source = I2C_CLK_SRC_DEFAULT;
    bus.glitch_ignore_cnt = 7;
    bus.flags.enable_internal_pullup = true;
    i2c_master_bus_handle_t handle = nullptr;
    ESP_ERROR_CHECK(i2c_new_master_bus(&bus, &handle));
    i2c_device_config_t device = {};
    device.device_address = kScdAddress;
    device.scl_speed_hz = 100000;
    ESP_ERROR_CHECK(i2c_master_bus_add_device(handle, &device, &scd41));
    vTaskDelay(pdMS_TO_TICKS(30));
    // The sensor refuses this if it kept running while the board rebooted.
    if (i2c_master_transmit(scd41, kScdStart, sizeof kScdStart, kI2cTimeoutMs) != ESP_OK) {
        ESP_LOGW(kTag, "SCD41 did not take the start command");
    }

    uart_config_t uart = {};
    uart.baud_rate = 9600;
    uart.data_bits = UART_DATA_8_BITS;
    uart.stop_bits = UART_STOP_BITS_1;
    ESP_ERROR_CHECK(uart_driver_install(kPmsPort, 512, 0, 0, nullptr, 0));
    ESP_ERROR_CHECK(uart_param_config(kPmsPort, &uart));
    ESP_ERROR_CHECK(
        uart_set_pin(kPmsPort, UART_PIN_NO_CHANGE, CONFIG_VENTVIGIL_PMS_RX, UART_PIN_NO_CHANGE, UART_PIN_NO_CHANGE));
}

std::optional<vv::Measurement> sensors_read() {
    std::array<uint8_t, 9> raw{};
    std::optional<vv::Climate> climate;
    if (i2c_master_transmit(scd41, kScdRead, sizeof kScdRead, kI2cTimeoutMs) == ESP_OK) {
        vTaskDelay(pdMS_TO_TICKS(10));
        if (i2c_master_receive(scd41, raw.data(), raw.size(), kI2cTimeoutMs) == ESP_OK) {
            climate = vv::parse_scd41(raw);
        }
    }
    // It sends a frame about every second. Skip the old ones.
    std::array<uint8_t, 128> serial{};
    uart_flush_input(kPmsPort);
    const int n = uart_read_bytes(kPmsPort, serial.data(), serial.size(), pdMS_TO_TICKS(2500));
    const auto pm25 = n > 0 ? vv::parse_pms5003(serial.data(), static_cast<size_t>(n)) : std::nullopt;

    if (!climate || !pm25) {
        ESP_LOGW(kTag, "no data from %s", climate ? "PMS5003" : "SCD41");
        return std::nullopt;
    }
    return vv::Measurement{climate->co2_ppm, *pm25, climate->temperature_c, climate->humidity_pct};
}

#endif
