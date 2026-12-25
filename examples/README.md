# Macaron 3D Examples

Each folder is a self-contained Macaron project with a `macaron.json` manifest
and a `scene.mac` source script. Build one with:

```bash
go run ./cmd/macaron check examples/01_stylized_character
go run ./cmd/macaron build examples/01_stylized_character
```

The `build` command writes the `.glb` named by the project manifest, ready to
import into Godot, Unity, Unreal Engine, Blender, or any other glTF 2.0 tool.

| Example | What it demonstrates |
|---------|----------------------|
| `01_stylized_character` | Full humanoid rig, mirrored bones, smooth skinning, Idle / Walk / Wave clips, two-bone leg IK |
| `02_mech_walker` | Rigid hard-surface attachment, mirrored limbs, IK-assisted walk, turret scan clip |
| `03_treasure_chest` | Hinged prop rig, squash/overshoot lid animation, one-shot and looping clips |
| `04_procedural_tentacle` | Loop-generated 8-bone chain, tapered extrusions, smoothed skin weights, wave animation |
| `05_watchtower_diorama` | Grouped architectural composition plus a rigged floating beacon |
| `06_sword_and_shield` | Static game props using `poly()`, grouped hierarchies, PBR materials, and UV packing |
| `07_bot_buddies` | Two stylized robots with boxy hard-surface anatomy, mirrored dynamic rigs, joint balls, pincer hands, head-tilt / head-scratch / walk clips |
| `08_bot_buddy` | Multi-file composition example: imported components, higher-order `Bot`, slot replacement, shared rig, plus procedural Idle / Walk / Run / Jump clips and two-bone leg IK |

Rigged assets export skeletons, inverse bind matrices, normalized `JOINTS_0` /
`WEIGHTS_0` data, and one glTF animation per Macaron clip.
