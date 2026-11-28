# SPDX-License-Identifier: MIT
cmake_minimum_required(VERSION 3.20)

project(betterbazzite-kcm VERSION 1.0.0 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

find_package(ECM 6.0 REQUIRED NO_MODULE)
set(CMAKE_MODULE_PATH ${ECM_MODULE_PATH} ${CMAKE_MODULE_PATH})
include(KDEInstallDirs)
include(KDECMakeSettings)

find_package(Qt6 6.5 REQUIRED COMPONENTS Core Gui Quick)
find_package(KF6 6.0 REQUIRED COMPONENTS CoreAddons Config KCMUtils)

kcmutils_add_qml_kcm(kcm_betterbazzite SOURCES src/betterbazzitekcm.cpp)
target_link_libraries(kcm_betterbazzite PRIVATE
    Qt6::Core Qt6::Gui Qt6::Quick
    KF6::CoreAddons KF6::ConfigCore KF6::KCMUtils KF6::KCMUtilsQuick
)
