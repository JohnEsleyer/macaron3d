#define _POSIX_C_SOURCE 200809L
#include "mc_json.h"

#include <ctype.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>

static void skip_ws(const char **p) {
    while (**p && isspace((unsigned char)**p)) (*p)++;
}

static bool parse_str(const char **p, char *out, int out_size) {
    skip_ws(p);
    if (**p != '"') return false;
    (*p)++;
    int n = 0;
    while (**p && **p != '"') {
        char c = **p;
        if (c == '\\' && (*p)[1]) {
            (*p)++;
            c = **p;
        }
        if (n + 1 < out_size) out[n++] = c;
        (*p)++;
    }
    if (**p != '"') return false;
    (*p)++;
    out[n] = '\0';
    return true;
}

static bool parse_num(const char **p, float *out) {
    skip_ws(p);
    char *end = NULL;
    double v = strtod(*p, &end);
    if (end == *p) return false;
    *p = end;
    *out = (float)v;
    return true;
}

static bool parse_bool(const char **p, bool *out) {
    skip_ws(p);
    if (strncmp(*p, "true", 4) == 0) {
        *p += 4;
        *out = true;
        return true;
    }
    if (strncmp(*p, "false", 5) == 0) {
        *p += 5;
        *out = false;
        return true;
    }
    return false;
}

static void skip_value(const char **p) {
    skip_ws(p);
    char c = **p;
    if (c == '"') {
        char tmp[16];
        parse_str(p, tmp, (int)sizeof(tmp));
    } else if (c == '{') {
        int depth = 0;
        while (**p) {
            if (**p == '"') {
                char tmp[16];
                parse_str(p, tmp, (int)sizeof(tmp));
                continue;
            }
            if (**p == '{') depth++;
            else if (**p == '}') {
                depth--;
                (*p)++;
                if (depth == 0) break;
                continue;
            }
            (*p)++;
        }
    } else if (c == '[') {
        int depth = 0;
        while (**p) {
            if (**p == '"') {
                char tmp[16];
                parse_str(p, tmp, (int)sizeof(tmp));
                continue;
            }
            if (**p == '[') depth++;
            else if (**p == ']') {
                depth--;
                (*p)++;
                if (depth == 0) break;
                continue;
            }
            (*p)++;
        }
    } else {
        while (**p && **p != ',' && **p != '}' && **p != ']' && !isspace((unsigned char)**p)) (*p)++;
    }
}

static void parse_material_obj(const char **p, MCMaterialEntry *e) {
    skip_ws(p);
    if (**p != '{') { skip_value(p); return; }
    (*p)++;
    e->color[0] = e->color[1] = e->color[2] = e->color[3] = 1.0f;
    e->opacity = 1.0f;
    while (**p) {
        skip_ws(p);
        if (**p == '}') { (*p)++; break; }
        if (**p == ',') { (*p)++; continue; }
        char key[64];
        if (!parse_str(p, key, (int)sizeof(key))) break;
        skip_ws(p);
        if (**p != ':') break;
        (*p)++;
        if (strcmp(key, "texture") == 0) {
            parse_str(p, e->texture, (int)sizeof(e->texture));
        } else if (strcmp(key, "opacity") == 0) {
            parse_num(p, &e->opacity);
        } else if (strcmp(key, "double_sided") == 0) {
            parse_bool(p, &e->double_sided);
        } else if (strcmp(key, "color") == 0) {
            skip_ws(p);
            if (**p == '[') {
                (*p)++;
                for (int i = 0; i < 4; i++) {
                    skip_ws(p);
                    if (**p == ']') break;
                    parse_num(p, &e->color[i]);
                    skip_ws(p);
                    if (**p == ',') (*p)++;
                }
                while (**p && **p != ']') (*p)++;
                if (**p == ']') (*p)++;
            } else {
                skip_value(p);
            }
        } else {
            skip_value(p);
        }
    }
}

bool mc_find_project_root(const char *start_dir, char *out_root, int out_size) {
    char cur[1024];
    snprintf(cur, sizeof(cur), "%s", start_dir && start_dir[0] ? start_dir : ".");
    for (int i = 0; i < 6; i++) {
        char path[1200];
        struct stat st;
        snprintf(path, sizeof(path), "%s/macaron.json", cur);
        if (stat(path, &st) == 0 && !S_ISDIR(st.st_mode)) {
            snprintf(out_root, (size_t)out_size, "%s", cur);
            return true;
        }
        char *slash = strrchr(cur, '/');
        if (!slash) {
            snprintf(cur, sizeof(cur), "..");
        } else if (slash == cur) {
            cur[1] = '\0';
        } else {
            *slash = '\0';
        }
    }
    return false;
}

bool mc_manifest_load(const char *project_root, MCManifest *out) {
    memset(out, 0, sizeof(*out));
    snprintf(out->version, sizeof(out->version), "0.2.0");
    snprintf(out->mesh, sizeof(out->mesh), "mesh.obj");
    snprintf(out->script, sizeof(out->script), "scene.mac");

    char path[1200];
    snprintf(path, sizeof(path), "%s/macaron.json", project_root);
    FILE *fp = fopen(path, "rb");
    if (!fp) return false;

    fseek(fp, 0, SEEK_END);
    long sz = ftell(fp);
    fseek(fp, 0, SEEK_SET);
    if (sz <= 0 || sz > 4 * 1024 * 1024) {
        fclose(fp);
        return false;
    }
    char *buf = (char *)malloc((size_t)sz + 1);
    if (!buf) {
        fclose(fp);
        return false;
    }
    size_t nread = fread(buf, 1, (size_t)sz, fp);
    fclose(fp);
    buf[nread] = '\0';

    const char *p = buf;
    skip_ws(&p);
    if (*p != '{') { free(buf); return false; }
    p++;

    while (*p) {
        skip_ws(&p);
        if (*p == '}') break;
        if (*p == ',') { p++; continue; }
        char key[64];
        if (!parse_str(&p, key, (int)sizeof(key))) break;
        skip_ws(&p);
        if (*p != ':') break;
        p++;

        if (strcmp(key, "name") == 0) parse_str(&p, out->name, (int)sizeof(out->name));
        else if (strcmp(key, "version") == 0) parse_str(&p, out->version, (int)sizeof(out->version));
        else if (strcmp(key, "created") == 0) parse_str(&p, out->created, (int)sizeof(out->created));
        else if (strcmp(key, "mesh") == 0) parse_str(&p, out->mesh, (int)sizeof(out->mesh));
        else if (strcmp(key, "script") == 0) parse_str(&p, out->script, (int)sizeof(out->script));
        else if (strcmp(key, "materials") == 0) {
            skip_ws(&p);
            if (*p == '{') {
                p++;
                while (*p) {
                    skip_ws(&p);
                    if (*p == '}') { p++; break; }
                    if (*p == ',') { p++; continue; }
                    char obj_name[128];
                    if (!parse_str(&p, obj_name, (int)sizeof(obj_name))) break;
                    skip_ws(&p);
                    if (*p != ':') break;
                    p++;
                    if (out->material_count < MC_MAX_MATERIALS) {
                        MCMaterialEntry *e = &out->materials[out->material_count++];
                        memset(e, 0, sizeof(*e));
                        snprintf(e->name, sizeof(e->name), "%s", obj_name);
                        parse_material_obj(&p, e);
                    } else {
                        skip_value(&p);
                    }
                }
            } else {
                skip_value(&p);
            }
        } else {
            skip_value(&p);
        }
    }

    free(buf);
    return true;
}

static void write_escaped(FILE *fp, const char *s) {
    fputc('"', fp);
    for (; *s; s++) {
        if (*s == '"' || *s == '\\') fputc('\\', fp);
        fputc(*s, fp);
    }
    fputc('"', fp);
}

bool mc_manifest_save(const char *project_root, const MCManifest *m) {
    char path[1200];
    snprintf(path, sizeof(path), "%s/macaron.json", project_root);
    FILE *fp = fopen(path, "wb");
    if (!fp) return false;

    fprintf(fp, "{\n");
    fprintf(fp, "  \"name\": "); write_escaped(fp, m->name); fprintf(fp, ",\n");
    fprintf(fp, "  \"version\": "); write_escaped(fp, m->version[0] ? m->version : "0.2.0"); fprintf(fp, ",\n");
    if (m->created[0]) {
        fprintf(fp, "  \"created\": "); write_escaped(fp, m->created); fprintf(fp, ",\n");
    }
    fprintf(fp, "  \"mesh\": "); write_escaped(fp, m->mesh[0] ? m->mesh : "mesh.obj"); fprintf(fp, ",\n");
    fprintf(fp, "  \"script\": "); write_escaped(fp, m->script[0] ? m->script : "scene.mac");
    if (m->material_count > 0) {
        fprintf(fp, ",\n  \"materials\": {\n");
        for (int i = 0; i < m->material_count; i++) {
            const MCMaterialEntry *e = &m->materials[i];
            fprintf(fp, "    "); write_escaped(fp, e->name); fprintf(fp, ": {\n");
            if (e->texture[0]) {
                fprintf(fp, "      \"texture\": "); write_escaped(fp, e->texture); fprintf(fp, ",\n");
            }
            fprintf(fp, "      \"color\": [%.4g, %.4g, %.4g, %.4g],\n",
                    e->color[0], e->color[1], e->color[2], e->color[3]);
            fprintf(fp, "      \"opacity\": %.4g%s\n",
                    e->opacity > 0.0f ? e->opacity : 1.0f,
                    e->double_sided ? "," : "");
            if (e->double_sided) {
                fprintf(fp, "      \"double_sided\": true\n");
            }
            fprintf(fp, "    }%s\n", (i + 1 < m->material_count) ? "," : "");
        }
        fprintf(fp, "  }\n");
    } else {
        fprintf(fp, "\n");
    }
    fprintf(fp, "}\n");
    fclose(fp);
    return true;
}

void mc_manifest_set_material(MCManifest *m, const char *obj_name,
                              const char *tex_rel_path,
                              const float color[4], float opacity, bool double_sided) {
    int idx = -1;
    for (int i = 0; i < m->material_count; i++) {
        if (strcmp(m->materials[i].name, obj_name) == 0) {
            idx = i;
            break;
        }
    }
    if (idx < 0) {
        if (m->material_count >= MC_MAX_MATERIALS) return;
        idx = m->material_count++;
    }
    MCMaterialEntry *e = &m->materials[idx];
    snprintf(e->name, sizeof(e->name), "%s", obj_name);
    snprintf(e->texture, sizeof(e->texture), "%s", tex_rel_path ? tex_rel_path : "");
    for (int i = 0; i < 4; i++) e->color[i] = color[i];
    e->opacity = opacity > 0.0f ? opacity : 1.0f;
    e->double_sided = double_sided;
}

const MCMaterialEntry *mc_manifest_get_material(const MCManifest *m, const char *obj_name) {
    for (int i = 0; i < m->material_count; i++) {
        if (strcmp(m->materials[i].name, obj_name) == 0) return &m->materials[i];
    }
    return NULL;
}
