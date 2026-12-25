# Humanoid Presets — Bot Buddy (No Antenna)

Modular anthropomorphic preset library built with Macaron composition (`import`,
`component`, `slot`, and `replace`). The default character is **Bot Buddy
without an antenna** in canonical **T-pose**, **Y-up**, facing **+Z**.

## Layout

```text
presets/humanoid/
├── macaron.json         # Default full character project (Bot Buddy, no antenna)
├── scene.mac            # Full character + all 5 animations
├── materials.mac        # Shared PBR material palette
├── rig.mac              # Canonical BotRig skeleton
├── character.mac        # Composable Bot() assembly with swappable part slots
├── head/
│   ├── default.mac      # Box head (no antenna) — default
│   ├── visor.mac        # Armored helmet + glowing visor
│   ├── round.mac        # Friendly rounded head
│   └── antenna.mac      # Classic Bot Buddy head with antenna
├── torso/
│   ├── default.mac      # Standard chest, core, backpack, hourglass neck
│   └── armored.mac      # Heavy armored torso with chestplate & shoulder guards
├── arm/
│   ├── default.mac      # Cylindrical arm + twin pincer claws
│   └── gauntlet.mac     # Armored forearm gauntlet + blocky fist
├── leg/
│   ├── default.mac      # Cylindrical leg + compact foot
│   └── boot.mac         # Armored shin + heavy boot
└── animations/
    ├── idle.mac         # Reusable Idle clip (2.0s loop)
    ├── walk.mac         # Reusable Walk clip (1.0s loop, leg IK)
    ├── run.mac          # Reusable Run clip (0.64s loop, leg IK)
    ├── jump.mac         # Reusable Jump clip (1.2s one-shot)
    ├── wave.mac         # Reusable Wave clip (1.4s loop)
    ├── idle/            # Standalone preview project: macaron-view presets/humanoid/animations/idle
    ├── walk/            # Standalone preview project: macaron-view presets/humanoid/animations/walk
    ├── run/             # Standalone preview project: macaron-view presets/humanoid/animations/run
    ├── jump/            # Standalone preview project: macaron-view presets/humanoid/animations/jump
    └── wave/            # Standalone preview project: macaron-view presets/humanoid/animations/wave
```

## Swapping Body Parts

Every part slot (`torso`, `head`, `arm_l`, `arm_r`, `leg_l`, `leg_r`) can be
replaced in one line inside any character or animation project:

```mac
import "../../head/visor.mac" as visor_head
import "../../leg/boot.mac" as heavy_leg

obj "Character" = char.Bot(rig_name: "BotRig") {
    replace "head" = visor_head.Head(rig_name: "BotRig")
    replace "leg_l" = heavy_leg.Leg(side: 1, tag: "_L", rig_name: "BotRig")
    replace "leg_r" = heavy_leg.Leg(side: -1, tag: "_R", rig_name: "BotRig")
}
```

## Preview & Build

```bash
macaron-view presets/humanoid
macaron-view presets/humanoid/animations/walk
macaron check presets/humanoid
macaron build presets/humanoid --glb
```
