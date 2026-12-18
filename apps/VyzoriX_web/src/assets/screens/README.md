# Screenshots

Drop screenshots into the topic folder that matches what they show:

| Folder | What it shows |
|:--|:--|
| `devices/` | device list, enrolment, device detail |
| `terminal/` | terminal, commands and device operations |
| `telemetry/` | telemetry dashboard |
| `logs/` | logs |
| `alerts/` | alert rules and attention |
| `updates/` | update pipeline / rollouts |
| `provisioning/` | provisioning and guides |
| `permissions/` | permissions and roles |
| `dashboard/` | home / estate overview |

The public site discovers every image under these folders at build time
(`png`, `jpg`, `jpeg`, `webp`, `avif`). The first image in a folder, sorted by
filename, is that topic's primary screenshot. Replace the file or add a new one
and the site picks it up on the next build — no code changes.

Current captures are **700×1500 portrait** (mobile viewport, 620–720 px wide
class). The public site renders each screenshot inside a phone/tablet frame, and
the frame follows the image's own aspect ratio, so a portrait capture becomes a
phone and a landscape capture becomes a tablet.
