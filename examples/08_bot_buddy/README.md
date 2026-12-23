# Bot Buddy — procedural walk, run, and jump

A single stylized green robot in canonical **T-pose**, **Y-up**, facing **+Z**,
with a full `BotRig` skeleton and four procedural animation clips authored
directly in `scene.mac`. No Mixamo or external animation files are required.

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
