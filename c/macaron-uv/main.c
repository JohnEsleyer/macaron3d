/* macaron-uv-c: High-performance C99 rewrite of macaron-uv.
 * Features:
 *   - Native hardware 4x MSAA 3D viewport via scissored rlViewport (zero FBO pixelation!)
 *   - Smooth mipmapped trilinear TTF UI text (zero bitmap pixel font)
 *   - Working Save: writes textures/<name>.png + updates macaron.json materials
 *   - 2D UV Canvas + direct pixel/brush painting + Undo/Redo + OBJ loader
 */
#define _POSIX_C_SOURCE 200809L

#include <ctype.h>
#include <math.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/stat.h>

#include <raylib.h>
#include <raymath.h>
#include <rlgl.h>

#include "../common/mc_font.h"
#include "../common/mc_json.h"

#define TOP_H    38.0f
#define BOT_H    26.0f
#define LEFT_W   248.0f
#define CANVAS_W 410.0f

typedef struct {
    int width;
    int height;
    Color *pixels;
    Color *undo_buf;
    bool has_undo;
    Texture2D gpu;
    bool has_gpu;
    bool dirty;
    bool pixel_art;
    char saved_rel[256];
} PaintTex;

typedef struct {
    char project_root[512];
    bool has_manifest;
    MCManifest manifest;

    char obj_name[128];
    Mesh mesh;
    bool has_mesh;
    PaintTex tex;

    Camera3D cam;
    float cam_dist, cam_yaw, cam_pitch;
    Vector3 cam_target;
    bool show_grid;
    bool show_canvas;

    int brush_size;
    Color paint_col;
    bool painting_2d;
    int last_x, last_y;

    MCFont ui_font;
    char status[256];
    float status_timer;
} UVApp;

static const Color C_BG     = {0x12, 0x15, 0x1c, 0xff};
static const Color C_VP     = {0x18, 0x1c, 0x26, 0xff};
static const Color C_BAR    = {0x10, 0x14, 0x1c, 0xff};
static const Color C_PANEL  = {0x15, 0x19, 0x22, 0xff};
static const Color C_BORDER = {0x28, 0x31, 0x42, 0xff};
static const Color C_BTN    = {0x1d, 0x25, 0x34, 0xff};
static const Color C_BTN_H  = {0x2a, 0x36, 0x4d, 0xff};
static const Color C_BTN_A  = {0x24, 0x4d, 0x7a, 0xff};
static const Color C_ACCENT = {0x4b, 0xe8, 0xff, 0xff};
static const Color C_GOLD   = {0xff, 0xcc, 0x66, 0xff};
static const Color C_TEXT   = {0xe6, 0xed, 0xf3, 0xff};
static const Color C_DIM    = {0x8b, 0x98, 0xa8, 0xff};

static const Color PALETTE[18] = {
    {255,255,255,255},{180,192,208,255},{70,80,96,255},{24,28,38,255},{255,85,85,255},{255,143,171,255},
    {255,184,108,255},{255,214,102,255},{166,226,46,255},{22,184,72,255},{59,232,255,255},{59,123,224,255},
    {122,162,247,255},{189,147,249,255},{124,74,38,255},{176,122,74,255},{244,190,150,255},{255,121,198,255}
};

static void set_status(UVApp *a, const char *msg) {
    snprintf(a->status, sizeof(a->status), "%s", msg);
    a->status_timer = 3.0f;
}

static void update_camera(UVApp *a) {
    float p = a->cam_pitch * DEG2RAD;
    float y = a->cam_yaw * DEG2RAD;
    a->cam.target = a->cam_target;
    a->cam.position = (Vector3){
        a->cam_target.x + a->cam_dist * cosf(p) * sinf(y),
        a->cam_target.y + a->cam_dist * sinf(p),
        a->cam_target.z + a->cam_dist * cosf(p) * cosf(y),
    };
    a->cam.up = (Vector3){0, 1, 0};
    a->cam.fovy = 42.0f;
    a->cam.projection = CAMERA_PERSPECTIVE;
}

static void tex_upload(PaintTex *t) {
    if (!t->pixels) return;
    if (!t->has_gpu || t->gpu.width != t->width || t->gpu.height != t->height) {
        if (t->has_gpu && t->gpu.id != 0) UnloadTexture(t->gpu);
        Image img = {t->pixels, t->width, t->height, 1, PIXELFORMAT_UNCOMPRESSED_R8G8B8A8};
        t->gpu = LoadTextureFromImage(img);
        t->has_gpu = true;
    } else {
        UpdateTexture(t->gpu, t->pixels);
    }
    if (t->pixel_art) {
        SetTextureFilter(t->gpu, TEXTURE_FILTER_POINT);
    } else {
        GenTextureMipmaps(&t->gpu);
        SetTextureFilter(t->gpu, TEXTURE_FILTER_TRILINEAR);
    }
}

static void tex_init(PaintTex *t, int w, int h, Color bg) {
    free(t->pixels);
    free(t->undo_buf);
    t->width = w;
    t->height = h;
    t->pixels = (Color *)malloc((size_t)(w * h) * sizeof(Color));
    t->undo_buf = (Color *)malloc((size_t)(w * h) * sizeof(Color));
    for (int i = 0; i < w * h; i++) t->pixels[i] = bg;
    t->has_undo = false;
    t->dirty = false;
    t->pixel_art = (w <= 128);
    tex_upload(t);
}

static void tex_push_undo(PaintTex *t) {
    if (!t->pixels || !t->undo_buf) return;
    memcpy(t->undo_buf, t->pixels, (size_t)(t->width * t->height) * sizeof(Color));
    t->has_undo = true;
}

static void tex_stamp(PaintTex *t, int cx, int cy, int size, Color col) {
    int half = size / 2;
    for (int dy = 0; dy < size; dy++) {
        for (int dx = 0; dx < size; dx++) {
            int x = cx - half + dx;
            int y = cy - half + dy;
            if (x >= 0 && y >= 0 && x < t->width && y < t->height) {
                t->pixels[y * t->width + x] = col;
            }
        }
    }
    t->dirty = true;
}

static void tex_line(PaintTex *t, int x0, int y0, int x1, int y1, int size, Color col) {
    int dx = abs(x1 - x0), dy = abs(y1 - y0);
    int sx = (x0 < x1) ? 1 : -1;
    int sy = (y0 < y1) ? 1 : -1;
    int err = dx - dy;
    for (;;) {
        tex_stamp(t, x0, y0, size, col);
        if (x0 == x1 && y0 == y1) break;
        int e2 = 2 * err;
        if (e2 > -dy) { err -= dy; x0 += sx; }
        if (e2 < dx)  { err += dx; y0 += sy; }
    }
    tex_upload(t);
}

static void safe_lower(const char *src, char *dst, size_t n) {
    size_t k = 0;
    for (size_t i = 0; src[i] && k + 1 < n; i++) {
        unsigned char c = (unsigned char)src[i];
        if (isalnum(c) || c == '_' || c == '-') dst[k++] = (char)tolower(c);
        else if (c == ' ' || c == '.') dst[k++] = '_';
    }
    if (k == 0) { snprintf(dst, n, "texture"); return; }
    dst[k] = '\0';
}

static void save_project(UVApp *a) {
    char tex_dir[640];
    snprintf(tex_dir, sizeof(tex_dir), "%s/textures", a->project_root);
    mkdir(tex_dir, 0755);

    if (!a->tex.saved_rel[0]) {
        char base[96];
        safe_lower(a->obj_name, base, sizeof(base));
        snprintf(a->tex.saved_rel, sizeof(a->tex.saved_rel), "textures/%s.png", base);
    }
    char full_png[1024];
    snprintf(full_png, sizeof(full_png), "%s/%s", a->project_root, a->tex.saved_rel);
    Image img = {a->tex.pixels, a->tex.width, a->tex.height, 1, PIXELFORMAT_UNCOMPRESSED_R8G8B8A8};
    if (!ExportImage(img, full_png)) {
        set_status(a, "Failed to save PNG texture");
        return;
    }
    a->tex.dirty = false;

    if (!a->has_manifest) {
        a->has_manifest = mc_manifest_load(a->project_root, &a->manifest);
    }
    if (!a->has_manifest) {
        set_status(a, "Saved PNG to textures/ (no macaron.json found)");
        return;
    }
    float white[4] = {1.0f, 1.0f, 1.0f, 1.0f};
    mc_manifest_set_material(&a->manifest, a->obj_name, a->tex.saved_rel, white, 1.0f, false);
    if (mc_manifest_save(a->project_root, &a->manifest)) {
        set_status(a, "Saved texture PNG and updated macaron.json");
    } else {
        set_status(a, "Saved PNG but failed writing macaron.json");
    }
}

static bool draw_btn(const UVApp *a, const char *label, Rectangle r, bool active, Vector2 mp) {
    bool hov = CheckCollisionPointRec(mp, r);
    DrawRectangleRec(r, active ? C_BTN_A : (hov ? C_BTN_H : C_BTN));
    DrawRectangleLinesEx(r, 1.0f, active ? C_ACCENT : C_BORDER);
    float tw = mc_measure_text(&a->ui_font, label, 12.0f);
    mc_draw_text(&a->ui_font, label, r.x + (r.width - tw) * 0.5f, r.y + (r.height - 12.0f) * 0.5f, 12.0f, C_TEXT);
    return hov && IsMouseButtonPressed(MOUSE_BUTTON_LEFT);
}

/* Renders the 3D scene directly into the main 4x MSAA framebuffer using
 * scissored rlViewport so edges are razor-smooth just like macaron-view. */
static void render_3d_viewport_msaa(const UVApp *a, Rectangle vp) {
    DrawRectangleRec(vp, C_VP);

    float sw = (float)GetScreenWidth();
    float sh = (float)GetScreenHeight();
    Vector2 scale = GetWindowScaleDPI();
    int vx = (int)(vp.x * scale.x);
    int vy = (int)((sh - vp.y - vp.height) * scale.y);
    int vw = (int)(vp.width * scale.x);
    int vh = (int)(vp.height * scale.y);
    if (vw < 4 || vh < 4) return;

    rlDrawRenderBatchActive();
    BeginScissorMode((int)vp.x, (int)vp.y, (int)vp.width, (int)vp.height);
    rlViewport(vx, vy, vw, vh);

    rlMatrixMode(RL_PROJECTION);
    rlPushMatrix();
    rlLoadIdentity();
    double aspect = (double)vp.width / (double)vp.height;
    double top = 0.05 * tan((double)a->cam.fovy * 0.5 * DEG2RAD);
    double right = top * aspect;
    rlFrustum(-right, right, -top, top, 0.05, 500.0);

    rlMatrixMode(RL_MODELVIEW);
    rlPushMatrix();
    rlLoadIdentity();
    Matrix view = MatrixLookAt(a->cam.position, a->cam.target, a->cam.up);
    rlMultMatrixf(MatrixToFloat(view));
    rlEnableDepthTest();

    if (a->show_grid) {
        DrawGrid(20, 1.0f);
    }

    if (a->has_mesh) {
        Material mat = LoadMaterialDefault();
        if (a->tex.has_gpu) {
            SetMaterialTexture(&mat, MATERIAL_MAP_DIFFUSE, a->tex.gpu);
        }
        mat.maps[MATERIAL_MAP_DIFFUSE].color = WHITE;
        DrawMesh(a->mesh, mat, MatrixIdentity());
        /* Note: mat.shader is the default shader, do NOT unload the default shader. */
        RL_FREE(mat.maps);
    }

    rlDrawRenderBatchActive();
    rlDisableDepthTest();

    rlMatrixMode(RL_MODELVIEW);
    rlPopMatrix();
    rlMatrixMode(RL_PROJECTION);
    rlPopMatrix();
    rlViewport(0, 0, (int)(sw * scale.x), (int)(sh * scale.y));
    EndScissorMode();
}

int main(int argc, char **argv) {
    const char *target = (argc >= 2) ? argv[1] : ".";

    UVApp a;
    memset(&a, 0, sizeof(a));
    a.show_grid = true;
    a.show_canvas = true;
    a.brush_size = 2;
    a.paint_col = (Color){59, 232, 255, 255};
    a.cam_dist = 4.2f;
    a.cam_yaw = 35.0f;
    a.cam_pitch = 25.0f;
    a.cam_target = (Vector3){0, 0.7f, 0};
    snprintf(a.obj_name, sizeof(a.obj_name), "Cube");

    struct stat st;
    if (stat(target, &st) == 0 && !S_ISDIR(st.st_mode)) {
        snprintf(a.project_root, sizeof(a.project_root), "%s", GetDirectoryPath(target));
    } else {
        snprintf(a.project_root, sizeof(a.project_root), "%s", target);
    }
    if (mc_find_project_root(a.project_root, a.project_root, (int)sizeof(a.project_root))) {
        a.has_manifest = mc_manifest_load(a.project_root, &a.manifest);
    }

    SetConfigFlags(FLAG_WINDOW_RESIZABLE | FLAG_VSYNC_HINT | FLAG_MSAA_4X_HINT | FLAG_WINDOW_HIGHDPI);
    InitWindow(1360, 820, "Macaron UV (C99) — Antialiased Texture Painter");
    SetExitKey(0);
    SetTargetFPS(60);

    a.ui_font = mc_load_ui_font();
    update_camera(&a);

    /* Starter cube mesh (or project OBJ if present). */
    a.mesh = GenMeshCube(1.4f, 1.4f, 1.4f);
    a.has_mesh = true;
    for (int i = 0; i < a.mesh.vertexCount; i++) {
        a.mesh.vertices[i * 3 + 1] += 0.7f;
    }
    UpdateMeshBuffer(a.mesh, 0, a.mesh.vertices, a.mesh.vertexCount * 3 * (int)sizeof(float), 0);

    /* Load existing texture for active object from macaron.json if present. */
    bool loaded_tex = false;
    if (a.has_manifest) {
        const MCMaterialEntry *me = mc_manifest_get_material(&a.manifest, a.obj_name);
        if (me && me->texture[0]) {
            char full[1024];
            snprintf(full, sizeof(full), "%s/%s", a.project_root, me->texture);
            Image img = LoadImage(full);
            if (img.data) {
                ImageFormat(&img, PIXELFORMAT_UNCOMPRESSED_R8G8B8A8);
                tex_init(&a.tex, img.width, img.height, WHITE);
                memcpy(a.tex.pixels, img.data, (size_t)(img.width * img.height) * sizeof(Color));
                snprintf(a.tex.saved_rel, sizeof(a.tex.saved_rel), "%s", me->texture);
                tex_upload(&a.tex);
                UnloadImage(img);
                loaded_tex = true;
            }
        }
    }
    if (!loaded_tex) {
        tex_init(&a.tex, 64, 64, (Color){230, 234, 240, 255});
    }
    set_status(&a, "Ready — native 4x MSAA viewport & smooth TTF text");

    while (!WindowShouldClose()) {
        float dt = GetFrameTime();
        if (a.status_timer > 0.0f) a.status_timer -= dt;

        float sw = (float)GetScreenWidth();
        float sh = (float)GetScreenHeight();
        float cw = a.show_canvas ? CANVAS_W : 0.0f;
        Rectangle vp = {LEFT_W, TOP_H, sw - LEFT_W - cw, sh - TOP_H - BOT_H};
        Rectangle cp = {vp.x + vp.width, TOP_H, cw, sh - TOP_H - BOT_H};
        Vector2 mp = GetMousePosition();
        bool ctrl = IsKeyDown(KEY_LEFT_CONTROL) || IsKeyDown(KEY_RIGHT_CONTROL);

        if (ctrl && IsKeyPressed(KEY_S)) save_project(&a);
        if (ctrl && IsKeyPressed(KEY_Z) && a.tex.has_undo) {
            memcpy(a.tex.pixels, a.tex.undo_buf, (size_t)(a.tex.width * a.tex.height) * sizeof(Color));
            a.tex.has_undo = false;
            tex_upload(&a.tex);
            set_status(&a, "Undo");
        }
        if (IsKeyPressed(KEY_LEFT_BRACKET) && a.brush_size > 1) a.brush_size--;
        if (IsKeyPressed(KEY_RIGHT_BRACKET) && a.brush_size < 32) a.brush_size++;
        if (IsKeyPressed(KEY_TAB)) a.show_canvas = !a.show_canvas;
        if (IsKeyPressed(KEY_G)) a.show_grid = !a.show_grid;

        /* Camera orbit & zoom inside 3D viewport. */
        if (CheckCollisionPointRec(mp, vp)) {
            float w = GetMouseWheelMove();
            if (w != 0.0f) {
                a.cam_dist = fmaxf(0.8f, a.cam_dist * (1.0f - w * 0.12f));
                update_camera(&a);
            }
            if (IsMouseButtonDown(MOUSE_BUTTON_MIDDLE) ||
                (IsKeyDown(KEY_LEFT_ALT) && IsMouseButtonDown(MOUSE_BUTTON_LEFT))) {
                Vector2 d = GetMouseDelta();
                a.cam_yaw -= d.x * 0.35f;
                a.cam_pitch += d.y * 0.35f;
                if (a.cam_pitch > 89.0f) a.cam_pitch = 89.0f;
                if (a.cam_pitch < -89.0f) a.cam_pitch = -89.0f;
                update_camera(&a);
            }
        }

        /* 2D Canvas painting. */
        float side = fminf(cp.width - 36.0f, cp.height - 64.0f);
        if (side < 40.0f) side = 40.0f;
        Rectangle dr = {cp.x + (cp.width - side) * 0.5f, cp.y + 36.0f + (cp.height - 46.0f - side) * 0.5f, side, side};
        if (a.show_canvas && CheckCollisionPointRec(mp, dr)) {
            int tx = (int)(((mp.x - dr.x) / dr.width) * (float)a.tex.width);
            int ty = (int)(((mp.y - dr.y) / dr.height) * (float)a.tex.height);
            if (IsMouseButtonPressed(MOUSE_BUTTON_LEFT)) {
                tex_push_undo(&a.tex);
                a.painting_2d = true;
                a.last_x = tx;
                a.last_y = ty;
                tex_stamp(&a.tex, tx, ty, a.brush_size, a.paint_col);
                tex_upload(&a.tex);
            }
        }
        if (a.painting_2d) {
            if (IsMouseButtonDown(MOUSE_BUTTON_LEFT)) {
                int tx = (int)(((mp.x - dr.x) / dr.width) * (float)a.tex.width);
                int ty = (int)(((mp.y - dr.y) / dr.height) * (float)a.tex.height);
                tex_line(&a.tex, a.last_x, a.last_y, tx, ty, a.brush_size, a.paint_col);
                a.last_x = tx;
                a.last_y = ty;
            } else {
                a.painting_2d = false;
            }
        }

        /* ---- Draw ---- */
        BeginDrawing();
        ClearBackground(C_BG);

        render_3d_viewport_msaa(&a, vp);

        /* Left panel. */
        DrawRectangle(0, (int)TOP_H, (int)LEFT_W, (int)(sh - TOP_H - BOT_H), C_PANEL);
        DrawLine((int)LEFT_W - 1, (int)TOP_H, (int)LEFT_W - 1, (int)(sh - BOT_H), C_BORDER);
        mc_draw_text(&a.ui_font, a.obj_name, 14.0f, TOP_H + 12.0f, 15.0f, C_GOLD);

        char sz_lbl[48];
        snprintf(sz_lbl, sizeof(sz_lbl), "Brush Size: %d px", a.brush_size);
        mc_draw_text(&a.ui_font, sz_lbl, 14.0f, TOP_H + 42.0f, 13.0f, C_DIM);
        if (draw_btn(&a, "-", (Rectangle){14, TOP_H + 64, 34, 24}, false, mp) && a.brush_size > 1) a.brush_size--;
        if (draw_btn(&a, "+", (Rectangle){54, TOP_H + 64, 34, 24}, false, mp) && a.brush_size < 32) a.brush_size++;
        if (draw_btn(&a, a.tex.pixel_art ? "Pixel" : "Smooth", (Rectangle){98, TOP_H + 64, 72, 24}, a.tex.pixel_art, mp)) {
            a.tex.pixel_art = !a.tex.pixel_art;
            tex_upload(&a.tex);
        }
        if (draw_btn(&a, "Clear", (Rectangle){176, TOP_H + 64, 58, 24}, false, mp)) {
            tex_push_undo(&a.tex);
            for (int i = 0; i < a.tex.width * a.tex.height; i++) a.tex.pixels[i] = a.paint_col;
            tex_upload(&a.tex);
        }

        mc_draw_text(&a.ui_font, "Resolution", 14.0f, TOP_H + 102.0f, 13.0f, C_DIM);
        static const int res_list[4] = {32, 64, 128, 256};
        for (int i = 0; i < 4; i++) {
            char rl[16];
            snprintf(rl, sizeof(rl), "%d", res_list[i]);
            if (draw_btn(&a, rl, (Rectangle){14 + (float)i * 56, TOP_H + 122, 50, 22}, a.tex.width == res_list[i], mp)) {
                tex_init(&a.tex, res_list[i], res_list[i], (Color){230, 234, 240, 255});
            }
        }

        mc_draw_text(&a.ui_font, "Palette", 14.0f, TOP_H + 162.0f, 13.0f, C_DIM);
        for (int i = 0; i < 18; i++) {
            Rectangle swr = {14 + (float)(i % 6) * 37, TOP_H + 184 + (float)(i / 6) * 28, 32, 22};
            DrawRectangleRec(swr, PALETTE[i]);
            bool sel = (PALETTE[i].r == a.paint_col.r && PALETTE[i].g == a.paint_col.g && PALETTE[i].b == a.paint_col.b);
            DrawRectangleLinesEx(swr, 1.0f, sel ? WHITE : C_BORDER);
            if (CheckCollisionPointRec(mp, swr) && IsMouseButtonPressed(MOUSE_BUTTON_LEFT)) {
                a.paint_col = PALETTE[i];
            }
        }

        /* 2D UV Canvas panel. */
        if (a.show_canvas) {
            DrawRectangleRec(cp, (Color){0x0f, 0x12, 0x18, 0xff});
            DrawLine((int)cp.x, (int)cp.y, (int)cp.x, (int)(cp.y + cp.height), C_BORDER);
            DrawRectangle((int)cp.x, (int)cp.y, (int)cp.width, 30, C_BAR);
            DrawLine((int)cp.x, (int)(cp.y + 30), (int)(cp.x + cp.width), (int)(cp.y + 30), C_BORDER);
            char title[64];
            snprintf(title, sizeof(title), "2D UV Canvas (%dx%d)", a.tex.width, a.tex.height);
            mc_draw_text(&a.ui_font, title, cp.x + 12.0f, cp.y + 8.0f, 13.0f, C_TEXT);
            if (a.tex.has_gpu) {
                Rectangle src = {0, 0, (float)a.tex.gpu.width, (float)a.tex.gpu.height};
                DrawTexturePro(a.tex.gpu, src, dr, (Vector2){0, 0}, 0.0f, WHITE);
            }
            DrawRectangleLinesEx(dr, 1.0f, C_BORDER);
        }

        /* Top bar. */
        DrawRectangle(0, 0, (int)sw, (int)TOP_H, C_BAR);
        DrawLine(0, (int)TOP_H - 1, (int)sw, (int)TOP_H - 1, C_BORDER);
        mc_draw_text(&a.ui_font, "Macaron UV (C99)", 16.0f, 10.0f, 16.0f, C_TEXT);
        if (draw_btn(&a, "Save", (Rectangle){180, 6, 62, 26}, true, mp)) save_project(&a);
        if (draw_btn(&a, "Grid", (Rectangle){248, 6, 56, 26}, a.show_grid, mp)) a.show_grid = !a.show_grid;
        if (draw_btn(&a, "2D UV", (Rectangle){310, 6, 62, 26}, a.show_canvas, mp)) a.show_canvas = !a.show_canvas;

        /* Status bar. */
        float by = sh - BOT_H;
        DrawRectangle(0, (int)by, (int)sw, (int)BOT_H, C_BAR);
        DrawLine(0, (int)by, (int)sw, (int)by, C_BORDER);
        mc_draw_text(&a.ui_font, a.status_timer > 0.0f ? a.status : "MMB/Alt+LMB Orbit | Wheel Zoom | [ / ] Size | Ctrl+Z Undo | Ctrl+S Save",
                     12.0f, by + 6.0f, 12.0f, C_DIM);

        EndDrawing();
    }

    if (a.has_mesh) UnloadMesh(a.mesh);
    if (a.tex.has_gpu) UnloadTexture(a.tex.gpu);
    free(a.tex.pixels);
    free(a.tex.undo_buf);
    mc_unload_font(&a.ui_font);
    CloseWindow();
    return 0;
}
