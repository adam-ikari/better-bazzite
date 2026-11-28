# SPDX-License-Identifier: MIT
#
# Built inside a Fedora container matching the target Bazzite release
# (Fedora 45), using a fast local mirror for dnf.

Name:           better-bazzite
Version:        1.0.0
Release:        7%{?dist}
Summary:        Give the focused window highest practical CPU priority on Bazzite
License:        MIT
URL:            https://github.com/yourname/better-bazzite
Source0:        %{name}-%{version}.tar.gz

%global bb_userunitdir %{_prefix}/lib/systemd/user

BuildRequires:  gcc
BuildRequires:  golang
BuildRequires:  cmake
BuildRequires:  extra-cmake-modules
BuildRequires:  qt6-qtbase-devel
BuildRequires:  qt6-qtdeclarative-devel
BuildRequires:  kf6-kcoreaddons-devel
BuildRequires:  kf6-kconfig-devel
BuildRequires:  kf6-kcmutils-devel

Requires:       python3
Requires:       sudo
Requires:       systemd
Requires:       kf6-kcmutils
Requires:       kf6-kirigami
Requires:       kf6-kconfig

%description
Tracks the window that currently has keyboard focus (KWin scripting on both
Wayland and X11, xdotool as an X11 fallback) and raises its priority to a safe
nice value of -10 so it gets CPU first. The previous window is restored when
focus moves away.

Privilege escalation is limited to a tiny setuid-free C wrapper listed in
/etc/sudoers.d/better-bazzite; the Go daemon itself runs entirely as the
ordinary desktop user. The Dolphin AppImage service menu uses Python.

%prep
%setup -q

%build
gcc -O2 -Wall -Wextra -o renice-wrapper helper/renice_wrapper.c

# Go 守护进程：依赖已 vendor 进仓库，离线可构建
(cd go && go build -mod=vendor -o better-bazzite .)

cmake -S kcm -B kcm-build \
    -DCMAKE_BUILD_TYPE=Release \
    -DCMAKE_INSTALL_PREFIX=%{_prefix} \
    -DKDE_INSTALL_LIBDIR=%{_lib}
cmake --build kcm-build -j%{_smp_build_ncpus}

%install
DESTDIR=%{buildroot} cmake --install kcm-build

install -D -p -m0755 renice-wrapper %{buildroot}%{_libexecdir}/%{name}/renice-wrapper
install -D -p -m0755 go/better-bazzite %{buildroot}%{_libexecdir}/%{name}/better-bazzite
install -D -p -m0755 dolphin/appimage_favorites.py %{buildroot}%{_libexecdir}/%{name}/appimage_favorites.py
install -D -p -m0755 dolphin/better-bazzite-appimage %{buildroot}%{_bindir}/better-bazzite-appimage
install -D -p -m0644 dolphin/better-bazzite-appimage.desktop %{buildroot}%{_datadir}/kio/servicemenus/better-bazzite-appimage.desktop

mkdir -p %{buildroot}%{_bindir}
cat > %{buildroot}%{_bindir}/better-bazzite <<EOF
#!/bin/sh
exec %{_libexecdir}/%{name}/better-bazzite "\$@"
EOF
chmod 0755 %{buildroot}%{_bindir}/better-bazzite

install -D -p -m0644 systemd/better-bazzite.service %{buildroot}%{bb_userunitdir}/better-bazzite.service
install -D -p -m0644 config/better-bazzite.conf.example %{buildroot}%{_datadir}/%{name}/config.ini.example
install -D -p -m0440 sudoers/better-bazzite %{buildroot}%{_sysconfdir}/sudoers.d/better-bazzite

install -d %{buildroot}%{bb_userunitdir}/graphical-session.target.wants
ln -s ../better-bazzite.service \
    %{buildroot}%{bb_userunitdir}/graphical-session.target.wants/better-bazzite.service

%files
%license LICENSE
%doc README.md
%{_bindir}/better-bazzite
%{_libexecdir}/%{name}/renice-wrapper
%{_libexecdir}/%{name}/better-bazzite
%{_libexecdir}/%{name}/appimage_favorites.py
%{_bindir}/better-bazzite-appimage
%{_datadir}/kio/servicemenus/better-bazzite-appimage.desktop
%{bb_userunitdir}/better-bazzite.service
%{bb_userunitdir}/graphical-session.target.wants/better-bazzite.service
%config(noreplace) %{_sysconfdir}/sudoers.d/better-bazzite
%{_datadir}/%{name}/config.ini.example
%{_libdir}/qt6/plugins/plasma/kcms/systemsettings/kcm_betterbazzite.so
%{_datadir}/applications/kcm_betterbazzite.desktop

%changelog
* Sat Nov 28 2026 better-bazzite <better-bazzite@localhost> - 1.0.0-7
- Fix nice at -10 and poll interval at 1s; remove both user controls
- Reject nice values below -10 in the privileged wrapper

* Sat Nov 28 2026 better-bazzite <better-bazzite@localhost> - 1.0.0-6
- Put the KCM in the valid system-administration category so System Settings shows it

* Sat Nov 28 2026 better-bazzite <better-bazzite@localhost> - 1.0.0-5
- Fix KCM QML: use DoubleSpinBox for fractional poll interval

* Sat Nov 28 2026 better-bazzite <better-bazzite@localhost> - 1.0.0-4
- Rewrite the focus daemon in Go with vendored godbus; drop Python D-Bus deps

* Sat Nov 28 2026 better-bazzite <better-bazzite@localhost> - 1.0.0-3
- Add Dolphin service menu to pin/remove AppImages in launcher favorites and taskbar

* Sat Nov 28 2026 better-bazzite <better-bazzite@localhost> - 1.0.0-2
- Add KDE System Settings module with live config reload

* Sat Nov 28 2026 better-bazzite <better-bazzite@localhost> - 1.0.0-1
- Initial package: KWin/xdotool focus detection, nice boost with sudo wrapper
