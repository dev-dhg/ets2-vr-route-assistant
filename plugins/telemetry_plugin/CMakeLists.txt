cmake_minimum_required(VERSION 3.20)
project(VRVoiceAssistant LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

# Source files
set(SOURCES
    src/plugin_main.cpp
    VRVoiceAssistant.def
)

add_library(VRVoiceAssistant SHARED ${SOURCES})

# Target x64 DLL
target_include_directories(VRVoiceAssistant PRIVATE
    ${CMAKE_CURRENT_SOURCE_DIR}/../../sdk/scs_sdk_1_16/include
)

# Link Windows Socket Library
target_link_libraries(VRVoiceAssistant PRIVATE
    ws2_32
)

# Export functions without name mangling
if(MSVC)
    target_compile_definitions(VRVoiceAssistant PRIVATE _CRT_SECURE_NO_WARNINGS)
endif()
