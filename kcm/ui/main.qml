/*
 * SPDX-License-Identifier: MIT
 */
import QtQuick
import QtQuick.Controls as QQC2
import QtQuick.Layouts
import org.kde.kirigami as Kirigami
import org.kde.kcmutils as KCMUtils

KCMUtils.SimpleKCM {
    id: root

    Kirigami.FormLayout {
        Layout.fillWidth: true

        QQC2.Label {
            Layout.fillWidth: true
            wrapMode: Text.WordWrap
            text: "让当前获得焦点的窗口优先使用 CPU，窗口失去焦点后自动还原原来的优先级。"
        }

        QQC2.Switch {
            Kirigami.FormData.label: "前台优先："
            text: checked ? "已启用" : "已禁用"
            checked: kcm.enabled
            onToggled: kcm.enabled = checked
        }

        QQC2.TextField {
            Kirigami.FormData.label: "不提速的进程："
            enabled: kcm.enabled
            Layout.fillWidth: true
            placeholderText: "用逗号分隔，例如 better-bazzite,sudo"
            text: kcm.ignore
            onEditingFinished: kcm.ignore = text
        }

        QQC2.Label {
            Layout.fillWidth: true
            wrapMode: Text.WordWrap
            text: "优先级固定为 nice -10，每秒检查一次焦点。点击「应用」后立即生效，无需重启服务。"
        }
    }
}
