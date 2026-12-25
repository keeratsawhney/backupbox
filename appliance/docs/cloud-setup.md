# Cloud: getting the app keys (once)

The box can only talk to OneDrive, Google Drive and Dropbox when its maker has registered it there as an app. That is free
and done once, not per box. Every owner then signs in to their own account on their own box.

Menus on these sites change now and then; what matters are the settings in **bold**. Enter the keys on the box's page on a
computer: System > Settings > Cloud > Set up. Keys never go into this repository. An image can carry them in
`/usr/share/bbx/cloud-apps.json` (`{"onedrive":{"id":"..."},"gdrive":{"id":"...","secret":"..."},"dropbox":{"id":"..."}}`).

## Dropbox
1. https://www.dropbox.com/developers/apps > Create app > **Scoped access**, **App folder**, any free name.
2. Permissions: **account_info.read, files.metadata.read, files.content.write**, then Submit (before anybody signs in).
3. Settings: copy the **App key**. The app secret is not needed.
4. A new app is in "development" and limited to a number of users; apply for production before selling.

## OneDrive
1. https://entra.microsoft.com > App registrations > New registration. Accounts: **any organizational directory and personal
   Microsoft accounts**. No redirect address.
2. Authentication: **Allow public client flows = Yes**.
3. API permissions > Microsoft Graph > Delegated: **Files.ReadWrite.AppFolder, offline_access**.
4. Overview: copy the **Application (client) ID**. No secret is needed.

## Google Drive
1. https://console.cloud.google.com > new project > enable the **Google Drive API**.
2. OAuth consent screen: External, scope **.../auth/drive.file** only. **Publish the app** ("In production"): while it is in
   "Testing", Google ends every sign-in after 7 days.
3. Credentials > Create > OAuth client ID > type **TVs and Limited Input devices**.
4. Copy the **client ID and the client secret**.

## What the box may do there
Only its own folder (Dropbox, OneDrive) or only files it made itself (Google Drive, folder "Backup Box"). It never deletes.
The sign-in is stored on the box's data partition, readable only by the system; signing out removes it.
