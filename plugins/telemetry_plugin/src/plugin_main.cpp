#define WIN32_LEAN_AND_MEAN
#define _WINSOCK_DEPRECATED_NO_WARNINGS
#include <windows.h>
#include <winsock2.h>
#include <ws2tcpip.h>

#include <stdio.h>
#include <stdlib.h>
#include <stdint.h>
#include <stdbool.h>
#include <string.h>
#include <chrono>
#include <mutex>
#include <string>

// SCS SDK Includes
#include "scssdk_telemetry.h"
#include "eurotrucks2/scssdk_eut2.h"
#include "eurotrucks2/scssdk_telemetry_eut2.h"
#include "amtrucks/scssdk_ats.h"
#include "amtrucks/scssdk_telemetry_ats.h"

#pragma comment(lib, "ws2_32.lib")

// Telemetry State Buffer
struct TelemetryState {
    float speed_mps = 0.0f;
    float rpm = 0.0f;
    int32_t gear = 0;
    int32_t displayed_gear = 0;
    float steering = 0.0f;
    float throttle = 0.0f;
    float brake = 0.0f;
    double pos_x = 0.0;
    double pos_y = 0.0;
    double pos_z = 0.0;
    float heading = 0.0f;
    float nav_distance_m = 0.0f;
    float nav_time_s = 0.0f;
    float speed_limit_mps = 0.0f;
    bool paused = false;
    bool truck_connected = false;
    bool parking_brake = false;
    // Driver rest (fatigue) info
    int32_t rest_stop_minutes = -1;         // rest.stop: in-game minutes until next rest stop
    int32_t mandatory_break_minutes = -1;   // mandatory.break: in-game minutes until next mandatory break
    // Truck wear (damage) as <0;1> per accessory
    float wear_engine = 0.0f;
    float wear_transmission = 0.0f;
    float wear_cabin = 0.0f;
    float wear_chassis = 0.0f;
    float wear_wheels = 0.0f;
    // Cargo damage of the active job as <0;1>
    float cargo_damage = 0.0f;
    // Active job configuration
    std::string job_cargo;
    std::string job_source_city;
    std::string job_destination_city;
    std::string job_destination_company;
    std::string job_market;
    uint32_t job_planned_distance_km = 0;
    bool job_is_cargo_loaded = false;
};

static TelemetryState g_state;
static std::mutex g_state_mutex;
static scs_log_t g_game_log = nullptr;

// Networking (UDP)
static SOCKET g_udp_socket = INVALID_SOCKET;
static sockaddr_in g_server_addr;
static sockaddr_in g_assistant_addr;
static bool g_net_initialized = false;
static std::chrono::steady_clock::time_point g_last_send_time;
static const int SEND_INTERVAL_MS = 33; // ~30 Hz

static void log_message(const char* msg) {
    if (g_game_log) {
        g_game_log(SCS_LOG_TYPE_message, msg);
    }
}

static bool init_network() {
    WSADATA wsa;
    if (WSAStartup(MAKEWORD(2, 2), &wsa) != 0) {
        log_message("[VRVoiceAssistant] WSAStartup failed");
        return false;
    }

    g_udp_socket = socket(AF_INET, SOCK_DGRAM, IPPROTO_UDP);
    if (g_udp_socket == INVALID_SOCKET) {
        log_message("[VRVoiceAssistant] Failed to create UDP socket");
        WSACleanup();
        return false;
    }

    // Set non-blocking mode
    u_long mode = 1;
    ioctlsocket(g_udp_socket, FIONBIO, &mode);

    memset(&g_server_addr, 0, sizeof(g_server_addr));
    g_server_addr.sin_family = AF_INET;
    g_server_addr.sin_port = htons(8766);
    g_server_addr.sin_addr.s_addr = inet_addr("127.0.0.1");

    memset(&g_assistant_addr, 0, sizeof(g_assistant_addr));
    g_assistant_addr.sin_family = AF_INET;
    g_assistant_addr.sin_port = htons(8767);
    g_assistant_addr.sin_addr.s_addr = inet_addr("127.0.0.1");

    g_net_initialized = true;
    log_message("[VRVoiceAssistant] UDP socket initialized targeting 127.0.0.1:8766 and 127.0.0.1:8767");
    return true;
}

static void cleanup_network() {
    if (g_udp_socket != INVALID_SOCKET) {
        closesocket(g_udp_socket);
        g_udp_socket = INVALID_SOCKET;
    }
    if (g_net_initialized) {
        WSACleanup();
        g_net_initialized = false;
    }
}

// SCS Channel Callbacks
SCSAPI_VOID telemetry_store_float(const scs_string_t name, const scs_u32_t index, const scs_value_t *const value, const scs_context_t context) {
    if (!value) return;
    std::lock_guard<std::mutex> lock(g_state_mutex);
    float* target = static_cast<float*>(context);
    *target = value->value_float.value;
}

SCSAPI_VOID telemetry_store_s32(const scs_string_t name, const scs_u32_t index, const scs_value_t *const value, const scs_context_t context) {
    if (!value) return;
    std::lock_guard<std::mutex> lock(g_state_mutex);
    int32_t* target = static_cast<int32_t*>(context);
    *target = value->value_s32.value;
}

SCSAPI_VOID telemetry_store_bool(const scs_string_t name, const scs_u32_t index, const scs_value_t *const value, const scs_context_t context) {
    if (!value) return;
    std::lock_guard<std::mutex> lock(g_state_mutex);
    bool* target = static_cast<bool*>(context);
    *target = (value->value_bool.value != 0);
}

SCSAPI_VOID telemetry_store_dplacement(const scs_string_t name, const scs_u32_t index, const scs_value_t *const value, const scs_context_t context) {
    if (!value) return;
    std::lock_guard<std::mutex> lock(g_state_mutex);
    g_state.pos_x = value->value_dplacement.position.x;
    g_state.pos_y = value->value_dplacement.position.y;
    g_state.pos_z = value->value_dplacement.position.z;
    g_state.heading = value->value_dplacement.orientation.heading;
}

static std::string json_escape(const std::string& s) {
    std::string out;
    out.reserve(s.size() + 4);
    for (char c : s) {
        if (c == '"' || c == '\\') {
            out.push_back('\\');
        }
        if (static_cast<unsigned char>(c) >= 0x20) {
            out.push_back(c);
        }
    }
    return out;
}

// SCS Event Callbacks
SCSAPI_VOID telemetry_configuration_handler(const scs_event_t event, const void *const event_info, const scs_context_t context) {
    const auto* info = static_cast<const scs_telemetry_configuration_t*>(event_info);
    if (!info || !info->id) return;
    if (strcmp(info->id, SCS_TELEMETRY_CONFIG_job) != 0) return;

    std::lock_guard<std::mutex> lock(g_state_mutex);
    g_state.job_cargo.clear();
    g_state.job_source_city.clear();
    g_state.job_destination_city.clear();
    g_state.job_destination_company.clear();
    g_state.job_market.clear();
    g_state.job_planned_distance_km = 0;
    g_state.job_is_cargo_loaded = false;

    if (!info->attributes) return;
    for (const scs_named_value_t* attr = info->attributes; attr->name != nullptr; ++attr) {
        if (strcmp(attr->name, SCS_TELEMETRY_CONFIG_ATTRIBUTE_cargo) == 0 && attr->value.type == SCS_VALUE_TYPE_string) {
            g_state.job_cargo = attr->value.value_string.value ? attr->value.value_string.value : "";
        } else if (strcmp(attr->name, SCS_TELEMETRY_CONFIG_ATTRIBUTE_source_city) == 0 && attr->value.type == SCS_VALUE_TYPE_string) {
            g_state.job_source_city = attr->value.value_string.value ? attr->value.value_string.value : "";
        } else if (strcmp(attr->name, SCS_TELEMETRY_CONFIG_ATTRIBUTE_destination_city) == 0 && attr->value.type == SCS_VALUE_TYPE_string) {
            g_state.job_destination_city = attr->value.value_string.value ? attr->value.value_string.value : "";
        } else if (strcmp(attr->name, SCS_TELEMETRY_CONFIG_ATTRIBUTE_destination_company) == 0 && attr->value.type == SCS_VALUE_TYPE_string) {
            g_state.job_destination_company = attr->value.value_string.value ? attr->value.value_string.value : "";
        } else if (strcmp(attr->name, SCS_TELEMETRY_CONFIG_ATTRIBUTE_job_market) == 0 && attr->value.type == SCS_VALUE_TYPE_string) {
            g_state.job_market = attr->value.value_string.value ? attr->value.value_string.value : "";
        } else if (strcmp(attr->name, SCS_TELEMETRY_CONFIG_ATTRIBUTE_planned_distance_km) == 0 && attr->value.type == SCS_VALUE_TYPE_u32) {
            g_state.job_planned_distance_km = attr->value.value_u32.value;
        } else if (strcmp(attr->name, SCS_TELEMETRY_CONFIG_ATTRIBUTE_is_cargo_loaded) == 0 && attr->value.type == SCS_VALUE_TYPE_bool) {
            g_state.job_is_cargo_loaded = (attr->value.value_bool.value != 0);
        }
    }
}

SCSAPI_VOID telemetry_pause_handler(const scs_event_t event, const void *const event_info, const scs_context_t context) {
    std::lock_guard<std::mutex> lock(g_state_mutex);
    g_state.paused = (event == SCS_TELEMETRY_EVENT_paused);
}

SCSAPI_VOID telemetry_frame_end(const scs_event_t event, const void *const event_info, const scs_context_t context) {
    if (!g_net_initialized || g_udp_socket == INVALID_SOCKET) return;

    auto now = std::chrono::steady_clock::now();
    auto elapsed = std::chrono::duration_cast<std::chrono::milliseconds>(now - g_last_send_time).count();
    if (elapsed < SEND_INTERVAL_MS) {
        return;
    }
    g_last_send_time = now;

    TelemetryState snapshot;
    {
        std::lock_guard<std::mutex> lock(g_state_mutex);
        snapshot = g_state;
    }

    float speed_kmh = snapshot.speed_mps * 3.6f;
    float limit_kmh = snapshot.speed_limit_mps * 3.6f;
    double timestamp = std::chrono::duration<double>(now.time_since_epoch()).count();

    char buffer[2048];
    int len = snprintf(buffer, sizeof(buffer),
        "{\"type\":\"telemetry\",\"timestamp\":%.3f,\"speed_kmh\":%.2f,\"rpm\":%.1f,\"gear\":%d,\"displayed_gear\":%d,"
        "\"throttle\":%.2f,\"brake\":%.2f,\"steering\":%.2f,"
        "\"world_position\":[%.2f,%.2f,%.2f],\"heading\":%.4f,\"navigation_distance_m\":%.1f,\"navigation_time_s\":%.1f,"
        "\"speed_limit_kmh\":%.1f,\"paused\":%s,\"truck_connected\":%s,\"parking_brake\":%s,"
        "\"rest_stop_minutes\":%d,\"mandatory_break_minutes\":%d,"
        "\"wear_engine\":%.4f,\"wear_transmission\":%.4f,\"wear_cabin\":%.4f,\"wear_chassis\":%.4f,\"wear_wheels\":%.4f,"
        "\"cargo_damage\":%.4f,"
        "\"job_cargo\":\"%s\",\"job_source_city\":\"%s\",\"job_destination_city\":\"%s\","
        "\"job_destination_company\":\"%s\",\"job_market\":\"%s\",\"job_planned_distance_km\":%u,\"job_is_cargo_loaded\":%s}",
        timestamp, speed_kmh, snapshot.rpm, snapshot.gear, snapshot.displayed_gear,
        snapshot.throttle, snapshot.brake, snapshot.steering,
        snapshot.pos_x, snapshot.pos_y, snapshot.pos_z, snapshot.heading, snapshot.nav_distance_m, snapshot.nav_time_s,
        limit_kmh, snapshot.paused ? "true" : "false", snapshot.truck_connected ? "true" : "false",
        snapshot.parking_brake ? "true" : "false",
        snapshot.rest_stop_minutes, snapshot.mandatory_break_minutes,
        snapshot.wear_engine, snapshot.wear_transmission, snapshot.wear_cabin,
        snapshot.wear_chassis, snapshot.wear_wheels, snapshot.cargo_damage,
        json_escape(snapshot.job_cargo).c_str(),
        json_escape(snapshot.job_source_city).c_str(),
        json_escape(snapshot.job_destination_city).c_str(),
        json_escape(snapshot.job_destination_company).c_str(),
        json_escape(snapshot.job_market).c_str(),
        snapshot.job_planned_distance_km,
        snapshot.job_is_cargo_loaded ? "true" : "false"
    );

    if (len > 0 && len < sizeof(buffer)) {
        sendto(g_udp_socket, buffer, len, 0, (struct sockaddr*)&g_server_addr, sizeof(g_server_addr));
        sendto(g_udp_socket, buffer, len, 0, (struct sockaddr*)&g_assistant_addr, sizeof(g_assistant_addr));
    }
}

// SCS Exported Plugin Entrypoints
SCSAPI_RESULT scs_telemetry_init(const scs_u32_t version, const scs_telemetry_init_params_t *const params) {
    if (version < SCS_TELEMETRY_VERSION_1_00) {
        return SCS_RESULT_unsupported;
    }

    const scs_telemetry_init_params_v100_t *const version_params = static_cast<const scs_telemetry_init_params_v100_t *>(params);
    g_game_log = version_params->common.log;
    log_message("[VRVoiceAssistant] Plugin initializing (SCS SDK 1.16)...");

    init_network();

    {
        std::lock_guard<std::mutex> lock(g_state_mutex);
        g_state.truck_connected = true;
        g_state.paused = false;
    }

    // Register Telemetry Channels
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_speed, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.speed_mps);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_engine_rpm, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.rpm);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_engine_gear, SCS_U32_NIL, SCS_VALUE_TYPE_s32, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_s32, &g_state.gear);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_displayed_gear, SCS_U32_NIL, SCS_VALUE_TYPE_s32, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_s32, &g_state.displayed_gear);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_effective_steering, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.steering);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_effective_throttle, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.throttle);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_effective_brake, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.brake);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_world_placement, SCS_U32_NIL, SCS_VALUE_TYPE_dplacement, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_dplacement, nullptr);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_parking_brake, SCS_U32_NIL, SCS_VALUE_TYPE_bool, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_bool, &g_state.parking_brake);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_navigation_distance, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.nav_distance_m);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_navigation_time, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.nav_time_s);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_navigation_speed_limit, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.speed_limit_mps);

    // Driver rest (fatigue) info: time until next rest stop / mandatory break in in-game minutes
    version_params->register_for_channel(SCS_TELEMETRY_CHANNEL_next_rest_stop, SCS_U32_NIL, SCS_VALUE_TYPE_s32, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_s32, &g_state.rest_stop_minutes);
    version_params->register_for_channel(SCS_TELEMETRY_CHANNEL_next_mandatory_break, SCS_U32_NIL, SCS_VALUE_TYPE_s32, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_s32, &g_state.mandatory_break_minutes);

    // Truck wear (damage) <0;1> per accessory
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_wear_engine, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.wear_engine);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_wear_transmission, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.wear_transmission);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_wear_cabin, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.wear_cabin);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_wear_chassis, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.wear_chassis);
    version_params->register_for_channel(SCS_TELEMETRY_TRUCK_CHANNEL_wear_wheels, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.wear_wheels);

    // Cargo damage of the active job <0;1> (only fires while a job/trailer is active)
    version_params->register_for_channel(SCS_TELEMETRY_JOB_CHANNEL_cargo_damage, SCS_U32_NIL, SCS_VALUE_TYPE_float, SCS_TELEMETRY_CHANNEL_FLAG_none, telemetry_store_float, &g_state.cargo_damage);

    // Register Events
    version_params->register_for_event(SCS_TELEMETRY_EVENT_configuration, telemetry_configuration_handler, nullptr);
    version_params->register_for_event(SCS_TELEMETRY_EVENT_paused, telemetry_pause_handler, nullptr);
    version_params->register_for_event(SCS_TELEMETRY_EVENT_started, telemetry_pause_handler, nullptr);
    version_params->register_for_event(SCS_TELEMETRY_EVENT_frame_end, telemetry_frame_end, nullptr);

    log_message("[VRVoiceAssistant] Successfully registered telemetry channels and event handlers.");
    return SCS_RESULT_ok;
}

SCSAPI_VOID scs_telemetry_shutdown(void) {
    log_message("[VRVoiceAssistant] Shutting down plugin...");
    cleanup_network();
    g_game_log = nullptr;
}

// No DllMain cleanup on purpose: closing sockets / WSACleanup inside the loader lock
// can deadlock. The game always calls scs_telemetry_shutdown before unloading the DLL.
