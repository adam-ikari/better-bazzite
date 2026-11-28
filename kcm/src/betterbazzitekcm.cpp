/*
 * SPDX-License-Identifier: MIT
 */
#include "betterbazzitekcm.h"

#include <KConfigGroup>
#include <KPluginFactory>
#include <KSharedConfig>

#include <QDir>
#include <QStandardPaths>

namespace
{
const char *const DefaultIgnore = "better-bazzite,sudo";
} // namespace

K_PLUGIN_CLASS_WITH_JSON(BetterBazziteKcm, "kcm_betterbazzite.json")

BetterBazziteKcm::BetterBazziteKcm(QObject *parent, const KPluginMetaData &metaData)
    : KQuickConfigModule(parent, metaData)
{
    setButtons(Apply | Default);
}

void BetterBazziteKcm::load()
{
    KSharedConfig::Ptr config = KSharedConfig::openConfig(QStringLiteral("better-bazzite/config.ini"));
    config->reparseConfiguration();
    const KConfigGroup group(config.data(), QStringLiteral("general"));

    m_enabled = group.readEntry("enabled", true);
    m_ignore = group.readEntry("ignore", QString::fromLatin1(DefaultIgnore));

    Q_EMIT settingsChanged();
    setNeedsSave(false);
}

void BetterBazziteKcm::save()
{
    const QString dir = QStandardPaths::writableLocation(QStandardPaths::GenericConfigLocation)
        + QStringLiteral("/better-bazzite");
    QDir().mkpath(dir);

    KSharedConfig::Ptr config = KSharedConfig::openConfig(QStringLiteral("better-bazzite/config.ini"));
    KConfigGroup group(config.data(), QStringLiteral("general"));

    group.writeEntry("enabled", m_enabled);
    group.deleteEntry("boost_nice");
    group.deleteEntry("poll_interval");
    group.writeEntry("ignore", m_ignore);
    config->sync();

    setNeedsSave(false);
}

void BetterBazziteKcm::defaults()
{
    m_enabled = true;
    m_ignore = QString::fromLatin1(DefaultIgnore);

    Q_EMIT settingsChanged();
    setNeedsSave(true);
}

bool BetterBazziteKcm::enabled() const
{
    return m_enabled;
}

QString BetterBazziteKcm::ignore() const
{
    return m_ignore;
}

void BetterBazziteKcm::setEnabled(bool value)
{
    if (m_enabled == value)
        return;
    m_enabled = value;
    setNeedsSave(true);
    Q_EMIT settingsChanged();
}

void BetterBazziteKcm::setIgnore(const QString &value)
{
    if (m_ignore == value)
        return;
    m_ignore = value;
    setNeedsSave(true);
    Q_EMIT settingsChanged();
}

#include "betterbazzitekcm.moc"
