# Cameras that send photos to the box

The box is an FTP server for cameras (System, Settings, Camera). Camera and box must be in the same Wi-Fi. This was
checked in the makers' manuals, **not yet with the real cameras**.

| Camera | FTP | Where in the menu |
|---|---|---|
| Sony A7 III (ILCE-7M3) | yes | MENU, Network, FTP Transfer Func. |
| Sony A7 IV, A7 V, A7S III, FX3 | yes | MENU, Network, FTP Transfer, FTP Transfer Func. (FX3 before version 2: Transfer/Remote) |
| Canon EOS R6 Mark II | yes | Network settings, Transfer images to FTP server; mode FTP, Passive mode Enable |
| Nikon Z6II | only with the WT-7 transmitter | without it: put the card into the box |

Type in: the address, port, user name and password from the box's Camera page. No secure protocol (FTPS, SFTP): choose
plain FTP. Then switch on automatic transfer. For photos right away choose JPEG only for the transfer; RAW files and
films are faster by card.

Several cameras: use `camera2`, `camera3` or a name such as `camera-a7m4` as the user name, all with the same password. Each
gets its own folder: `Camera/<day>/a7m4`. Two photos with the same name are both kept.
