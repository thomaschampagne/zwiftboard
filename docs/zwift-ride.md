# Zwift Ride grips

Support for the Zwift Ride handlebar grips. Verified on firmware 1.3.0 with a
hardware capture on 2026-11-30 (macOS, CoreBluetooth) unless marked otherwise;
the background comes from open-source projects, not from Zwift. The grips have
not been tested on Windows hardware yet; the BLE and key paths are the ones the
Click V2 uses there.

## What zwiftboard does

- Recognizes a grip by the Zwift manufacturer record (company `0x094A`), first
  byte `0x08` = LEFT, `0x07` = RIGHT. Both advertise as `Zwift Ride`.
- Connects **both** grips, like the Click V2 pods. They mirror like the Click
  V2 too: the RIGHT grip's buttons arrive from both grips, the LEFT grip's only
  from the left one; the shared hold count sends one key press either way.
- Decodes button frame `0x23`, protobuf field 1 bitmap, bit 0 = pressed, with
  Zwift's button names (`zwift.RideButtons`). The Click V2 uses the same bit
  layout, so the Ride table is a superset under different labels.
- Finds the characteristics by UUID across all services: firmware 1.3.0 serves
  them under the `0xFC82` service, older firmware under `00000001-19CA-…`.
- Ends the handshake with a bare `ff 04 00`, as BikeControl does once the Zwift
  app unlocked the grips (unverified whether it matters).
- Skips the Click V2's periodic `0x18` idle reset: a reboot may cost the grips
  their unlock, which zwiftboard cannot renew.
- Profiles `mywhoosh`/`mywhoosh-hd`: `RB`/`RS1`/`LS1` = `k` (gear up),
  `LB`/`RS2`/`LS2` = `i` (gear down); `A`/`Z`, `LEFT`/`RIGHT` steer as on the
  Click V2. `LB`, `LS1` and `LS2` sit on the left grip, so they need double mode.
- The status screen names the connected model and shows the Ride's buttons.

## Button bits

| Bit      | Name    | Bit      | Name      |
| -------- | ------- | -------- | --------- |
| `0x0001` | `LEFT`  | `0x0100` | `LS1`     |
| `0x0002` | `UP`    | `0x0200` | `LS2`     |
| `0x0004` | `RIGHT` | `0x0400` | `LB`      |
| `0x0008` | `DOWN`  | `0x0800` | `ONOFF_L` |
| `0x0010` | `A`     | `0x1000` | `RS1`     |
| `0x0020` | `B`     | `0x2000` | `RS2`     |
| `0x0040` | `Y`     | `0x4000` | `RB`      |
| `0x0080` | `Z`     | `0x8000` | `ONOFF_R` |

`LS1`/`LS2`/`LB`/`RS1`/`RS2`/`RB` are the names Zwift uses. This matches
BikeControl `zwift_ride.dart`; the protos in incyclist/qdomyos (which skip
`0x80` and `0x8000`) are wrong for this firmware.

## Unlock (Ride V2, firmware ≥ 1.3.0)

A locked Ride V2 hides its Zwift service entirely (no async or sync-rx
characteristic, so no `FF 03` challenge to answer). The d-lock exchange
zwiftboard runs for the Click V2 (`ctrl+z` sign-in) cannot reach it. The only
known unlock is the Zwift app:

1. Sign in to the Zwift app (not Companion).
2. Pair the trainer, then the Ride grips directly in Zwift.
3. Close Zwift, start zwiftboard. The unlock lasts about 24 h.

An unlocked grip echoes `RideOn` and sent no `FF 03` challenge during the
capture. A locked grip should show up in the log as
`required characteristics missing (services seen: …)` (not captured yet).
Firmware ≤ 1.2.x needs no unlock.

Sources: BikeControl `zwift_ride.dart` (`isRideV2`), `zwift_unlock.dart`,
`intl_en.arb` (`rideV2Instructions`); gaeljw/mywhoosh-zwift-ride README.

## Not supported

- **Analog paddles.** Frames carry repeated protobuf field 3
  (`{ location = 1; sint32 value = 2 }`, zigzag-encoded, location 0 = left,
  1 = right, value −100…100; seen in the capture). zwiftboard ignores them;
  MyWhoosh shifting does not need them.
- Unlocking a Ride V2 without the Zwift app.

## Open questions

1. Does the bare `ff 04 00` after the handshake matter?
2. Do the grips ever sleep when idle? They kept sending status frames (`0x2A`,
   `0x19`, `FF 05`) every few seconds for minutes, so the Click V2's ~65 s
   idle drop did not show up; a longer idle test is still missing.
3. What does a locked grip log, and what happens when the unlock expires mid-ride?

## Re-capture

```sh
zwiftboard -plain -v -p mywhoosh -log ride-capture.log
```

Press each button once with a pause in between; debug mode logs every frame and
names unknown bits `BIT<n>`.
