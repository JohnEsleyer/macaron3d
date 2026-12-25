#ifndef MC_JSON_H
#define MC_JSON_H

#include <stdbool.h>

#define MC_MAX_MATERIALS 128

typedef struct {
    char name[128];
    char texture[256];
    float color[4];
    float opacity;
    bool double_sided;
} MCMaterialEntry;

typedef struct {
    char name[128];
    char version[32];
    char created[64];
    char mesh[256];
    char script[256];
    MCMaterialEntry materials[MC_MAX_MATERIALS];
    int material_count;
} MCManifest;

/* Finds macaron.json starting at dir and walking up to 6 parent directories.
 * Writes the discovered project root into out_root. */
bool mc_find_project_root(const char *start_dir, char *out_root, int out_size);

/* Loads macaron.json from project_root into out. */
bool mc_manifest_load(const char *project_root, MCManifest *out);

/* Writes out back to <project_root>/macaron.json cleanly, preserving materials. */
bool mc_manifest_save(const char *project_root, const MCManifest *m);

/* Upserts a material entry keyed by object name. */
void mc_manifest_set_material(MCManifest *m, const char *obj_name,
                              const char *tex_rel_path,
                              const float color[4], float opacity, bool double_sided);

/* Finds a material entry by object name, or NULL if absent. */
const MCMaterialEntry *mc_manifest_get_material(const MCManifest *m, const char *obj_name);

#endif /* MC_JSON_H */
