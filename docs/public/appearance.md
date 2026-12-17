---
title: Appearance and themes
description: Import, preview and select themes for Kandev and its code viewers.
---

# Appearance and themes

Choose **Settings → Preferences → Appearance → Color theme** to preview a theme.
**Save changes** remembers it in this browser; **Reset** restores the saved choice.
System, Light and Dark remain available alongside installed package variants.
Themes can color the application, editors, diffs, highlighted code and terminals.

## Import a theme

An instance administrator can choose **Import theme** in Appearance or
**Settings → Plugins → Themes**. Upload a native theme `.tar.gz` package or a
standalone VS Code `.json` / `.jsonc` color theme. JSON comments and trailing
commas are accepted. If the file has no declared type, select Light or Dark.
Unscoped token foreground and background defaults fill missing editor colors;
explicit `colors.editor.*` values take precedence. Unscoped font styles appear
as unsupported in the compatibility report.

Choose **Review theme** to inspect variants, samples and compatibility findings,
then **Install themes**. Installation does not change anyone's selected theme.
Open Appearance, choose a variant and save it. Installed themes are available to
all authenticated users; each browser keeps its own selection.

A review expires after ten minutes. Review again if it expires or the installed
package changes before confirmation. Retrying a successful confirmation does not
install another copy.

## Browse and manage themes

Open **Settings > Plugins > Themes** to search and sort themes. Administrators
can select **Install** on a card to make a theme available to everyone on the
instance. Kandev verifies the package and installs it directly. File imports
still have a review step.

To use an installed theme, open **Settings > Preferences > Appearance**, choose
a variant under **Color Theme** and select **Save changes**. Installing a
package leaves your current colors unchanged.

Select **Remove** on the same card to remove all its variants from the
instance. If a theme has no marketplace card, as can happen with an imported
file, open **Settings > Plugins > Installed** and choose **Uninstall** for
that package. You can also enable, disable or update a theme in **Installed**.

Manual and automatic theme updates verify the selected release's kind, package ID, version
and SHA-256 digest before installation. A rejected update keeps the installed
version available.

If a saved theme becomes unavailable, Kandev uses its base appearance and keeps
the saved reference. Re-enable or reinstall the package to restore it, or select
a built-in theme. **Try again** refreshes inventory after a connection failure.

## Compatibility

Imports accept color data, not extension code, CSS, fonts, icons or external
includes. Unsupported VS Code roles use the base palette and appear in the review
report. TextMate rules work in Shiki and Pierre; portable syntax roles cover
Monaco and CodeMirror. Rendering can differ between languages and viewers.
Contrast findings are advisory; supplied colors are preserved.

After reload, the built-in scheme appears while authenticated theme data loads.
A fresh browser needs its own theme selection. To contribute a native package,
see [Theme authoring](themes-authoring.md).
