# Bot Buddy — procedural walk, run, and jump

A single stylized green robot in canonical **T-pose**, **Y-up**, facing **+Z**,
with a full `BotRig` skeleton and four procedural animation clips. No Mixamo or
external animation files are required.

The character is also the multi-file composition showcase:

| File | Role |
|------|------|
| `materials.mac` | Shared PBR material palette imported by the parts module |
| `parts/bot_parts.mac` | Reusable `Torso`, `Head`, `Arm`, `Leg`, `Beacon`, and higher-order `Bot` components |
| `scene.mac` | `BotRig` skeleton, composed `Buddy` object, slot replacement, and animation clips |

`scene.mac` imports the parts module with `import "parts/bot_parts.mac" as bot`,
assembles the character with `obj "Buddy" = bot.Bot(rig_name: "BotRig")`, and
customizes the head antenna through a slot replacement:

```mac
replace "Head.antenna" = bot.Beacon(rig_name: "BotRig", glow: beacon_glow)
```

Component parts are authored around their own `(0, 0, 0)` origin and attach to
the scene's shared rig, so the composed character keeps the same canonical
skeleton and animation clips.

## Clips

| Clip | Duration | Loop | Description |
|------|----------|------|-------------|
| `Idle` | 2.0s | yes | Breathing, relaxed arms, subtle head sway |
| `Walk` | 1.0s | yes | Two-bone leg IK foot placement, counter-swinging arms, spine twist |
| `Run` | 0.64s | yes | Forward lean, high knee drive, flight phases, strong arm swing |
| `Jump` | 1.2s | no | Anticipation crouch, launch, mid-air tuck, landing, recovery |

## Validate, preview, and build

```bash
macaron check examples/08_bot_buddy
macaron-view examples/08_bot_buddy   # cycle clips with [ and ], play with Space
macaron build examples/08_bot_buddy --glb
```

The build writes `bot_buddy.glb` with the skeleton, bind pose, skin weights,
and all four clips embedded.

The rig bone names (`Pelvis`, `Spine`, `Chest`, `Neck`, `Head`,
`Shoulder_L/R`, `UpperArm_L/R`, `ForeArm_L/R`, `Hand_L/R`, `Thigh_L/R`,
`Shin_L/R`, `Foot_L/R`) also match Macaron's canonical humanoid mapper.
