package core

// Permission code this module enforces. The permission itself lives in the database
// (migration 00008_plugin.sql). Plugins add their own permissions through their manifest.
const permPluginManage = "plugin:manage" // install, enable, disable and remove plugins
