# Security

## Supported versions

Fixes go into the newest `v1` release only; `v1` keeps its API ([ADR-0010](docs/adrs/ADR-0010.md)), so updating to it
breaks nothing.

| Version | Supported |
|---|---|
| The newest `v1.x.y` | Yes |
| Any `v0` release, or an older `v1` | No |

## Reporting a vulnerability

Report it privately through GitHub: on this repository, open **Security**, then **Report a vulnerability**
([direct link](https://github.com/pomentum/mydi/security/advisories/new)). Please do not open a public issue for it.

Say what is affected (the version, the system: Linux or Windows), how to reproduce it, and what it lets someone do. A report is
acknowledged within a week. A confirmed vulnerability is fixed in a new release, published with a GitHub security advisory that credits
the reporter unless they ask otherwise.

## Scope

mydi opens the machine's MIDI ports and plays what a program sends it. It opens no network connection, and reads no files but the
system's MIDI devices (on Linux `/dev/snd` and the names in `/proc/asound` or `/sys/class/sound`) and the folder of virtual ports a program names. A program that passes untrusted MIDI or JSON from elsewhere to mydi is in scope: a message that crashes the
hub, holds a port or a thread, or reaches past the folder of a virtual port is a vulnerability. What a program does with the ports it
allows, or with what it hears, is that program's.
