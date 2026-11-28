/*
 * SPDX-License-Identifier: MIT
 *
 * System Settings module for better-bazzite.
 *
 * The daemon watches ~/.config/better-bazzite/config.ini and reloads it
 * automatically, so save() only needs to write the file. No D-Bus or root
 * privileges are involved.
 */
#pragma once

#include <KQuickConfigModule>

#include <QString>

class BetterBazziteKcm : public KQuickConfigModule
{
    Q_OBJECT

    Q_PROPERTY(bool enabled READ enabled WRITE setEnabled NOTIFY settingsChanged)
    Q_PROPERTY(QString ignore READ ignore WRITE setIgnore NOTIFY settingsChanged)

public:
    BetterBazziteKcm(QObject *parent, const KPluginMetaData &metaData);

    void load() override;
    void save() override;
    void defaults() override;

    bool enabled() const;
    QString ignore() const;

    void setEnabled(bool value);
    void setIgnore(const QString &value);

Q_SIGNALS:
    void settingsChanged();

private:
    bool m_enabled = true;
    QString m_ignore = QStringLiteral("better-bazzite,sudo");
};
