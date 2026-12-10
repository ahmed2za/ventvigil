# Firmware

The program on the sensor: an ESP32 with ESP-IDF 6.1. Every 30 seconds it reads
the air and sends the values over MQTT, proving itself with its own certificate
([ADR 0003](../docs/adr/0003-device-identity-mtls.md)). While the broker is out of
reach it keeps up to 1,000 readings, a little over eight hours, and sends them
later in order.

It has run in QEMU only. The Wi-Fi and sensor code builds, but nobody has tried it
on a board yet.

## Try it without a board

With the stack running, from the repository root:

```sh
docker compose up qemu
```

The first run downloads ESP-IDF, about 4 GB. Then it builds the firmware, registers
a device in a room called Workshop, and starts the board. QEMU has no Wi-Fi and no
sensors, so this build uses an Ethernet port and makes its readings up.

## On a board

You need an SCD41 (CO₂, temperature, humidity) and a PMS5003 (PM2.5):

| Sensor  | Pin | ESP32   |
| ------- | --- | ------- |
| SCD41   | SDA | GPIO 21 |
| SCD41   | SCL | GPIO 22 |
| PMS5003 | TX  | GPIO 16 |

`idf.py menuconfig` can change the pins. Build and flash from this directory:

```sh
idf.py -p PORT flash monitor
```

The log starts with the device id. Register it, ask for an enrolment code (see the
[HTTP contract](../docs/contracts/http.md)) and put the settings in `setup.csv`:

```csv
key,type,encoding,value
ventvigil,namespace,,
wifi_ssid,data,string,my network
wifi_password,data,string,my password
api,data,string,https://ventvigil.example
broker,data,string,mqtts://ventvigil.example:8883
code,data,string,the enrolment code
```

```sh
python $IDF_PATH/components/nvs_flash/nvs_partition_generator/nvs_partition_gen.py \
  generate setup.csv setup.bin 0x6000
esptool -p PORT write-flash 0x9000 setup.bin
```

Delete both files afterwards: they hold the Wi-Fi password. BLE pairing will
replace this step.

The bundled Compose stack keeps the broker off the network, and the broker's
certificate covers only `mosquitto` and `localhost`. A real board needs the port
published and the broker's name added where `backend/cmd/ventvigil` calls `pki.Init`.

## Tests

`components/core` is plain C++, so its tests run on a computer:

```sh
cmake -S test -B build/test && cmake --build build/test && ctest --test-dir build/test
```
