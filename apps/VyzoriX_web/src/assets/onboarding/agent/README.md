# Agent install screenshots

Drop screenshots into the folder for the step they illustrate. The onboarding page
picks up the first image in each folder (sorted by filename) at build time — no code
change is needed. Accepted: png, jpg, jpeg, webp, avif.

| Folder | Step it shows |
| --- | --- |
| `install/` | Opening the downloaded APK / the install prompt |
| `sideload-warning/` | Play Protect warning with "Install anyway" |
| `accessibility-restricted/` | Accessibility → Vyzorix with the greyed-out toggle |
| `grant-restricted/` | App info → ⋯ → "Allow restricted settings" |
| `notification-start/` | The "Tap to start Vyzorix" notification |
| `pairing-code/` | The pairing code notification / the Device notifications page |

Portrait captures are best (the page frames them as a phone screenshot). A step with
no image renders a labelled placeholder naming its folder.
