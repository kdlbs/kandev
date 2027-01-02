---
title: Appearance and themes
description: Choose your interface language and select, preview or import themes for Kandev and its code viewers.
---

# Appearance and themes

Use Appearance to change the interface language or the colors of the app,
editors, diffs, highlighted code and terminals.

## Change the display language

Open **Settings > Preferences > Appearance**. Under **Display language**,
choose the language by its own name, such as **Русский** for Russian.
The change applies immediately and stays in this browser. Your task titles,
chat and diffs keep their original text.

To switch back from Russian, open **Настройки > Параметры > Оформление**
and choose **English** under **Язык интерфейса**.

## Change the theme

1. Press **Ctrl+K** or **Cmd+K**. On a phone, open the app menu and select
   **Search tasks** > **Commands**.
2. Select **Change theme**. Type a theme or package name to filter the list.
3. Select **System**, **Light**, **Dark** or an installed theme. Kandev saves
   your choice in this browser.

The checkmark shows the saved theme. Press **Esc** or select **Back** to
leave the list without changing it.

To preview a theme first, go to **Settings > Preferences > Appearance > Color Theme**.
Select **Save changes** to keep the preview or **Reset** to discard your edits.
Finish the preview before you use **Change theme**.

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
Use **Change theme** to select a variant. All signed-in users can choose
installed themes. Each browser keeps its own selection.

A review expires after ten minutes. Review again if it expires or the installed
package changes before confirmation. Retrying a successful confirmation does not
install another copy.

## Browse and manage themes

Open **Settings > Plugins > Themes** to search and sort themes. Administrators
can select **Install** on a card to make a theme available to everyone on the
instance. Kandev verifies the package and installs it directly. File imports
still have a review step.

Installing a package leaves your current colors unchanged. Use
[Change theme](#change-the-theme) to select a variant.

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
