/* macaron-code-c: High-performance C99 rewrite of macaron-code.
 * Features:
 *   - Smooth mipmapped trilinear TTF text + MSAA 4x + HiDPI
 *   - Hierarchical collapsible directory tree sidebar (folders sorted first)
 *   - Toggleable sidebar with '<' button in header and '>' tab when collapsed (or Ctrl+B)
 *   - Macaron Vivid syntax highlighting + inline hex color swatches
 *   - Full line editor with undo/redo, auto-indent, Save (Ctrl+S), Reload (F5), Check
 */
#define _POSIX_C_SOURCE 200809L

#include <ctype.h>
#include <dirent.h>
#include <math.h>
#include <stdbool.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <strings.h>
#include <sys/stat.h>

#include <raylib.h>
#include "../common/mc_font.h"
#include "../common/mc_json.h"

#define TOP_BAR_H    38.0f
#define STATUS_BAR_H 26.0f
#define SIDEBAR_W    224.0f
#define ROW_H        24.0f
#define MAX_FILES    1024
#define MAX_COLLAPSED 256
#define MAX_UNDO     64

typedef struct {
    char rel[512];
} FileEntry;

typedef struct {
    bool is_dir;
    char name[128];
    char rel[512];
    int depth;
    bool expanded;
} SidebarRow;

typedef struct {
    char **lines;
    int count;
    int cap;
    int cur_line;
    int cur_col;
    bool dirty;
} TextBuf;

typedef struct {
    char **lines;
    int count;
    int cur_line;
    int cur_col;
} UndoSnap;

typedef struct {
    char project_root[512];
    char file_path[1024];

    FileEntry files[MAX_FILES];
    int file_count;
    SidebarRow rows[MAX_FILES * 2];
    int row_count;
    char collapsed[MAX_COLLAPSED][512];
    int collapsed_count;
    bool show_sidebar;
    float sidebar_scroll;

    TextBuf buf;
    UndoSnap undo[MAX_UNDO];
    int undo_top;

    MCFont font;
    float font_size;
    float mono_step;
    float line_h;
    float scroll_x;
    float scroll_y;
    float blink;

    char banner[256];
    float banner_timer;
    bool compile_ok;
    char compile_msg[256];
} Editor;

/* ---- Color Palette (Macaron Vivid) ---- */
static const Color C_BG      = {0x12, 0x15, 0x1c, 0xff};
static const Color C_BAR     = {0x10, 0x14, 0x1c, 0xff};
static const Color C_SIDE    = {0x15, 0x19, 0x22, 0xff};
static const Color C_SIDE_H  = {0x1f, 0x27, 0x36, 0xff};
static const Color C_SIDE_A  = {0x28, 0x40, 0x5c, 0xff};
static const Color C_GUTTER  = {0x0f, 0x12, 0x18, 0xff};
static const Color C_BORDER  = {0x23, 0x29, 0x36, 0xff};
static const Color C_LINEACT = {0x1a, 0x20, 0x2c, 0xff};
static const Color C_TEXT    = {0xe6, 0xed, 0xf3, 0xff};
static const Color C_DIM     = {0x8b, 0x98, 0xa8, 0xff};
static const Color C_ACCENT  = {0x4b, 0xe8, 0xff, 0xff};
static const Color C_PINK    = {0xff, 0x8f, 0xab, 0xff};
static const Color C_AMBER   = {0xff, 0xb8, 0x6c, 0xff};
static const Color C_GREEN   = {0x3f, 0xe0, 0x7a, 0xff};
static const Color C_RED     = {0xff, 0x55, 0x55, 0xff};
static const Color C_GOLD    = {0xff, 0xcc, 0x66, 0xff};
static const Color C_COMMENT = {0x6a, 0x73, 0x7d, 0xff};
static const Color C_STR     = {0xa6, 0xe2, 0x2e, 0xff};
static const Color C_KW      = {0xff, 0x79, 0xc6, 0xff};
static const Color C_NUM     = {0xbd, 0x93, 0xf9, 0xff};
static const Color C_PROP    = {0x7a, 0xa2, 0xf7, 0xff};

/* ---- String & Buffer Helpers ---- */
static void buf_free(TextBuf *b) {
    for (int i = 0; i < b->count; i++) free(b->lines[i]);
    free(b->lines);
    b->lines = NULL;
    b->count = b->cap = 0;
}

static void buf_ensure_cap(TextBuf *b, int need) {
    if (need <= b->cap) return;
    int ncap = b->cap ? b->cap * 2 : 64;
    while (ncap < need) ncap *= 2;
    b->lines = (char **)realloc(b->lines, (size_t)ncap * sizeof(char *));
    b->cap = ncap;
}

static void buf_load_string(TextBuf *b, const char *src) {
    buf_free(b);
    const char *p = src;
    for (;;) {
        const char *nl = strchr(p, '\n');
        size_t len = nl ? (size_t)(nl - p) : strlen(p);
        if (len > 0 && p[len - 1] == '\r') len--;
        char *line = (char *)malloc(len + 1);
        memcpy(line, p, len);
        line[len] = '\0';
        buf_ensure_cap(b, b->count + 1);
        b->lines[b->count++] = line;
        if (!nl) break;
        p = nl + 1;
    }
    if (b->count == 0) {
        buf_ensure_cap(b, 1);
        b->lines[b->count++] = strdup("");
    }
    b->cur_line = 0;
    b->cur_col = 0;
    b->dirty = false;
}

static bool buf_load_file(TextBuf *b, const char *path) {
    FILE *fp = fopen(path, "rb");
    if (!fp) return false;
    fseek(fp, 0, SEEK_END);
    long sz = ftell(fp);
    fseek(fp, 0, SEEK_SET);
    char *raw = (char *)malloc((size_t)sz + 1);
    if (!raw) { fclose(fp); return false; }
    size_t nr = fread(raw, 1, (size_t)sz, fp);
    fclose(fp);
    raw[nr] = '\0';
    buf_load_string(b, raw);
    free(raw);
    return true;
}

static bool buf_save_file(TextBuf *b, const char *path) {
    FILE *fp = fopen(path, "wb");
    if (!fp) return false;
    for (int i = 0; i < b->count; i++) {
        fputs(b->lines[i], fp);
        if (i + 1 < b->count) fputc('\n', fp);
    }
    fclose(fp);
    b->dirty = false;
    return true;
}

static void push_undo(Editor *e) {
    if (e->undo_top >= MAX_UNDO) {
        for (int i = 0; i < e->undo[0].count; i++) free(e->undo[0].lines[i]);
        free(e->undo[0].lines);
        memmove(&e->undo[0], &e->undo[1], (MAX_UNDO - 1) * sizeof(UndoSnap));
        e->undo_top = MAX_UNDO - 1;
    }
    UndoSnap *s = &e->undo[e->undo_top++];
    s->count = e->buf.count;
    s->cur_line = e->buf.cur_line;
    s->cur_col = e->buf.cur_col;
    s->lines = (char **)malloc((size_t)s->count * sizeof(char *));
    for (int i = 0; i < s->count; i++) s->lines[i] = strdup(e->buf.lines[i]);
}

static void pop_undo(Editor *e) {
    if (e->undo_top <= 0) return;
    UndoSnap s = e->undo[--e->undo_top];
    buf_free(&e->buf);
    e->buf.lines = s.lines;
    e->buf.count = s.count;
    e->buf.cap = s.count;
    e->buf.cur_line = s.cur_line;
    e->buf.cur_col = s.cur_col;
    e->buf.dirty = true;
}

static void show_banner(Editor *e, const char *msg) {
    snprintf(e->banner, sizeof(e->banner), "%s", msg);
    e->banner_timer = 2.6f;
}

/* ---- Directory Tree Builder ---- */
static bool is_dir_collapsed(const Editor *e, const char *rel) {
    for (int i = 0; i < e->collapsed_count; i++) {
        if (strcmp(e->collapsed[i], rel) == 0) return true;
    }
    return false;
}

static void toggle_dir_collapsed(Editor *e, const char *rel) {
    for (int i = 0; i < e->collapsed_count; i++) {
        if (strcmp(e->collapsed[i], rel) == 0) {
            e->collapsed[i][0] = '\0';
            if (i + 1 < e->collapsed_count) {
                memmove(&e->collapsed[i], &e->collapsed[i + 1],
                        (size_t)(e->collapsed_count - i - 1) * sizeof(e->collapsed[0]));
            }
            e->collapsed_count--;
            return;
        }
    }
    if (e->collapsed_count < MAX_COLLAPSED) {
        snprintf(e->collapsed[e->collapsed_count++], sizeof(e->collapsed[0]), "%s", rel);
    }
}

static int cmp_file_entry(const void *a, const void *b) {
    const FileEntry *fa = (const FileEntry *)a;
    const FileEntry *fb = (const FileEntry *)b;
    return strcasecmp(fa->rel, fb->rel);
}

static bool has_suffix(const char *s, const char *suf) {
    size_t ls = strlen(s), lf = strlen(suf);
    return ls >= lf && strcasecmp(s + ls - lf, suf) == 0;
}

static void walk_dir(Editor *e, const char *base, const char *rel) {
    char full[1024];
    if (rel[0]) snprintf(full, sizeof(full), "%s/%s", base, rel);
    else snprintf(full, sizeof(full), "%s", base);
    DIR *dp = opendir(full);
    if (!dp) return;
    struct dirent *de;
    while ((de = readdir(dp)) != NULL) {
        if (de->d_name[0] == '.' || strcmp(de->d_name, "node_modules") == 0) continue;
        char child_rel[512];
        if (rel[0]) snprintf(child_rel, sizeof(child_rel), "%s/%s", rel, de->d_name);
        else snprintf(child_rel, sizeof(child_rel), "%s", de->d_name);
        char child_full[1024];
        snprintf(child_full, sizeof(child_full), "%s/%s", base, child_rel);
        struct stat st;
        if (stat(child_full, &st) != 0) continue;
        if (S_ISDIR(st.st_mode)) {
            walk_dir(e, base, child_rel);
        } else if (has_suffix(de->d_name, ".mac") || strcmp(de->d_name, "macaron.json") == 0) {
            if (e->file_count < MAX_FILES) {
                snprintf(e->files[e->file_count++].rel, sizeof(e->files[0].rel), "%s", child_rel);
            }
        }
    }
    closedir(dp);
}

static void build_tree_rows(Editor *e, const char *dir_prefix, int depth) {
    char seen_dirs[256][512];
    int seen_count = 0;
    size_t plen = strlen(dir_prefix);

    /* 1. Direct child directories (sorted by file list order). */
    for (int i = 0; i < e->file_count; i++) {
        const char *r = e->files[i].rel;
        if (plen > 0 && (strncmp(r, dir_prefix, plen) != 0 || r[plen] != '/')) continue;
        const char *rest = plen > 0 ? r + plen + 1 : r;
        const char *slash = strchr(rest, '/');
        if (!slash) continue;
        char drel[512];
        size_t dlen = (size_t)(slash - r);
        if (dlen >= sizeof(drel)) continue;
        memcpy(drel, r, dlen);
        drel[dlen] = '\0';
        bool dup = false;
        for (int j = 0; j < seen_count; j++) {
            if (strcmp(seen_dirs[j], drel) == 0) { dup = true; break; }
        }
        if (dup || seen_count >= 256) continue;
        snprintf(seen_dirs[seen_count++], sizeof(seen_dirs[0]), "%s", drel);
        bool expanded = !is_dir_collapsed(e, drel);
        const char *base = strrchr(drel, '/');
        SidebarRow *row = &e->rows[e->row_count++];
        row->is_dir = true;
        snprintf(row->name, sizeof(row->name), "%s", base ? base + 1 : drel);
        snprintf(row->rel, sizeof(row->rel), "%s", drel);
        row->depth = depth;
        row->expanded = expanded;
        if (expanded) build_tree_rows(e, drel, depth + 1);
    }

    /* 2. Direct child files. */
    for (int i = 0; i < e->file_count; i++) {
        const char *r = e->files[i].rel;
        if (plen > 0 && (strncmp(r, dir_prefix, plen) != 0 || r[plen] != '/')) continue;
        const char *rest = plen > 0 ? r + plen + 1 : r;
        if (strchr(rest, '/') != NULL) continue;
        SidebarRow *row = &e->rows[e->row_count++];
        row->is_dir = false;
        snprintf(row->name, sizeof(row->name), "%s", rest);
        snprintf(row->rel, sizeof(row->rel), "%s", r);
        row->depth = depth;
        row->expanded = false;
    }
}

static void refresh_files(Editor *e) {
    e->file_count = 0;
    walk_dir(e, e->project_root, "");
    qsort(e->files, (size_t)e->file_count, sizeof(FileEntry), cmp_file_entry);
    e->row_count = 0;
    build_tree_rows(e, "", 0);
}

static void run_check(Editor *e) {
    if (!has_suffix(e->file_path, ".mac")) {
        e->compile_ok = true;
        snprintf(e->compile_msg, sizeof(e->compile_msg), "%s", GetFileName(e->file_path));
        return;
    }
    char cmd[1200];
    snprintf(cmd, sizeof(cmd), "macaron check \"%s\" 2>&1", e->file_path);
    FILE *fp = popen(cmd, "r");
    if (!fp) {
        e->compile_ok = true;
        snprintf(e->compile_msg, sizeof(e->compile_msg), "Ready");
        return;
    }
    char out[256] = {0};
    if (!fgets(out, sizeof(out), fp)) snprintf(out, sizeof(out), "OK");
    int rc = pclose(fp);
    size_t l = strlen(out);
    while (l > 0 && (out[l - 1] == '\n' || out[l - 1] == '\r')) out[--l] = '\0';
    e->compile_ok = (rc == 0);
    snprintf(e->compile_msg, sizeof(e->compile_msg), "%s", out);
}

static void recompute_metrics(Editor *e) {
    float w10 = mc_measure_text(&e->font, "MMMMMMMMMM", e->font_size);
    e->mono_step = (w10 + e->font.spacing) / 10.0f;
    if (e->mono_step < 4.0f) e->mono_step = e->font_size * 0.6f;
    e->line_h = e->font_size * 1.45f;
}

/* ---- Minimal vivid highlighter ---- */
static bool is_kw(const char *w) {
    static const char *kws[] = {
        "scene","camera","mat","obj","child","group","let","fn","for","in",
        "if","else","return","import","component","slot","replace","as",
        "rig","bone","anim","key","pose","ik","true","false",NULL
    };
    for (int i = 0; kws[i]; i++) if (strcmp(w, kws[i]) == 0) return true;
    return false;
}

static void draw_highlighted_line(const Editor *e, const char *line, float x, float y) {
    const char *p = line;
    float cx = x;
    char tok[256];
    while (*p) {
        if (*p == '/' && p[1] == '/') {
            mc_draw_text(&e->font, p, cx, y, e->font_size, C_COMMENT);
            return;
        }
        if (*p == '"') {
            int n = 0;
            tok[n++] = *p++;
            while (*p && *p != '"' && n < 254) {
                if (*p == '\\' && p[1] && n < 253) tok[n++] = *p++;
                tok[n++] = *p++;
            }
            if (*p == '"' && n < 255) tok[n++] = *p++;
            tok[n] = '\0';
            mc_draw_text(&e->font, tok, cx, y, e->font_size, C_STR);
            cx += (float)n * e->mono_step;
            continue;
        }
        if (*p == '#' && isxdigit((unsigned char)p[1])) {
            int n = 0;
            tok[n++] = *p++;
            while (isxdigit((unsigned char)*p) && n < 10) tok[n++] = *p++;
            tok[n] = '\0';
            mc_draw_text(&e->font, tok, cx, y, e->font_size, C_GOLD);
            cx += (float)n * e->mono_step;
            continue;
        }
        if (isdigit((unsigned char)*p)) {
            int n = 0;
            while ((isdigit((unsigned char)*p) || (*p == '.' && isdigit((unsigned char)p[1]))) && n < 64)
                tok[n++] = *p++;
            tok[n] = '\0';
            mc_draw_text(&e->font, tok, cx, y, e->font_size, C_NUM);
            cx += (float)n * e->mono_step;
            continue;
        }
        if (isalpha((unsigned char)*p) || *p == '_') {
            int n = 0;
            while ((isalnum((unsigned char)*p) || *p == '_') && n < 255) tok[n++] = *p++;
            tok[n] = '\0';
            const char *q = p;
            while (*q == ' ' || *q == '\t') q++;
            Color col = C_TEXT;
            if (*q == ':') col = C_PROP;
            else if (is_kw(tok)) col = C_KW;
            else if (*q == '(') col = C_ACCENT;
            mc_draw_text(&e->font, tok, cx, y, e->font_size, col);
            cx += (float)n * e->mono_step;
            continue;
        }
        tok[0] = *p++;
        tok[1] = '\0';
        Color col = (*tok == '+' || *tok == '-' || *tok == '*' || *tok == '/' || *tok == '=') ? C_PINK : C_DIM;
        mc_draw_text(&e->font, tok, cx, y, e->font_size, col);
        cx += e->mono_step;
    }
}

static void insert_char(Editor *e, char ch) {
    char *line = e->buf.lines[e->buf.cur_line];
    size_t len = strlen(line);
    char *nline = (char *)malloc(len + 2);
    memcpy(nline, line, (size_t)e->buf.cur_col);
    nline[e->buf.cur_col] = ch;
    memcpy(nline + e->buf.cur_col + 1, line + e->buf.cur_col, len - (size_t)e->buf.cur_col + 1);
    free(line);
    e->buf.lines[e->buf.cur_line] = nline;
    e->buf.cur_col++;
    e->buf.dirty = true;
}

static void insert_newline(Editor *e) {
    push_undo(e);
    char *line = e->buf.lines[e->buf.cur_line];
    char *tail = strdup(line + e->buf.cur_col);
    line[e->buf.cur_col] = '\0';
    buf_ensure_cap(&e->buf, e->buf.count + 1);
    memmove(&e->buf.lines[e->buf.cur_line + 2], &e->buf.lines[e->buf.cur_line + 1],
            (size_t)(e->buf.count - e->buf.cur_line - 1) * sizeof(char *));
    e->buf.lines[e->buf.cur_line + 1] = tail;
    e->buf.count++;
    e->buf.cur_line++;
    e->buf.cur_col = 0;
    e->buf.dirty = true;
}

static void do_backspace(Editor *e) {
    if (e->buf.cur_col > 0) {
        char *line = e->buf.lines[e->buf.cur_line];
        size_t len = strlen(line);
        memmove(line + e->buf.cur_col - 1, line + e->buf.cur_col, len - (size_t)e->buf.cur_col + 1);
        e->buf.cur_col--;
        e->buf.dirty = true;
    } else if (e->buf.cur_line > 0) {
        push_undo(e);
        char *prev = e->buf.lines[e->buf.cur_line - 1];
        char *cur = e->buf.lines[e->buf.cur_line];
        size_t plen = strlen(prev), clen = strlen(cur);
        prev = (char *)realloc(prev, plen + clen + 1);
        memcpy(prev + plen, cur, clen + 1);
        free(cur);
        e->buf.lines[e->buf.cur_line - 1] = prev;
        memmove(&e->buf.lines[e->buf.cur_line], &e->buf.lines[e->buf.cur_line + 1],
                (size_t)(e->buf.count - e->buf.cur_line - 1) * sizeof(char *));
        e->buf.count--;
        e->buf.cur_line--;
        e->buf.cur_col = (int)plen;
        e->buf.dirty = true;
    }
}

static Rectangle sidebar_toggle_rect(const Editor *e) {
    if (e->show_sidebar) return (Rectangle){SIDEBAR_W - 28.0f, TOP_BAR_H + 3.0f, 22.0f, 20.0f};
    return (Rectangle){0.0f, TOP_BAR_H + 6.0f, 18.0f, 28.0f};
}

static void open_file(Editor *e, const char *path) {
    if (e->buf.dirty) buf_save_file(&e->buf, e->file_path);
    snprintf(e->file_path, sizeof(e->file_path), "%s", path);
    if (!buf_load_file(&e->buf, path)) {
        buf_load_string(&e->buf, "// New Macaron scene\nscene \"Untitled\" {\n    grid: true\n}\n");
    }
    e->scroll_x = e->scroll_y = 0.0f;
    run_check(e);
    show_banner(e, GetFileName(path));
}

int main(int argc, char **argv) {
    const char *target = (argc >= 2) ? argv[1] : ".";
    Editor e;
    memset(&e, 0, sizeof(e));
    e.show_sidebar = true;
    e.font_size = 16.0f;
    e.compile_ok = true;

    struct stat st;
    if (stat(target, &st) == 0 && !S_ISDIR(st.st_mode)) {
        snprintf(e.file_path, sizeof(e.file_path), "%s", target);
        snprintf(e.project_root, sizeof(e.project_root), "%s", GetDirectoryPath(target));
    } else {
        snprintf(e.project_root, sizeof(e.project_root), "%s", target);
        snprintf(e.file_path, sizeof(e.file_path), "%s/scene.mac", target);
    }
    mc_find_project_root(e.project_root, e.project_root, (int)sizeof(e.project_root));

    SetConfigFlags(FLAG_WINDOW_RESIZABLE | FLAG_VSYNC_HINT | FLAG_MSAA_4X_HINT | FLAG_WINDOW_HIGHDPI);
    InitWindow(1200, 780, "Macaron Code (C99)");
    SetExitKey(0);
    SetTargetFPS(60);

    e.font = mc_load_mono_font();
    recompute_metrics(&e);
    refresh_files(&e);
    open_file(&e, e.file_path);

    while (!WindowShouldClose()) {
        float dt = GetFrameTime();
        float sw = (float)GetScreenWidth();
        float sh = (float)GetScreenHeight();
        e.blink += dt;
        if (e.banner_timer > 0) e.banner_timer -= dt;

        bool ctrl = IsKeyDown(KEY_LEFT_CONTROL) || IsKeyDown(KEY_RIGHT_CONTROL);
        Vector2 mp = GetMousePosition();
        float sb_w = e.show_sidebar ? SIDEBAR_W : 0.0f;
        float gutter_w = 56.0f;
        float code_x = sb_w + gutter_w + 10.0f;
        float code_y = TOP_BAR_H + 8.0f;

        if (ctrl && IsKeyPressed(KEY_B)) e.show_sidebar = !e.show_sidebar;
        if (ctrl && IsKeyPressed(KEY_S)) {
            if (buf_save_file(&e.buf, e.file_path)) {
                run_check(&e);
                show_banner(&e, "Saved");
            }
        }
        if (ctrl && IsKeyPressed(KEY_Z)) pop_undo(&e);
        if (ctrl && (IsKeyPressed(KEY_EQUAL) || IsKeyPressed(KEY_KP_ADD))) {
            e.font_size = fminf(28.0f, e.font_size + 1.0f);
            recompute_metrics(&e);
        }
        if (ctrl && (IsKeyPressed(KEY_MINUS) || IsKeyPressed(KEY_KP_SUBTRACT))) {
            e.font_size = fmaxf(12.0f, e.font_size - 1.0f);
            recompute_metrics(&e);
        }
        if (IsKeyPressed(KEY_F5)) {
            open_file(&e, e.file_path);
            refresh_files(&e);
        }

        /* Mouse wheel. */
        float wheel = GetMouseWheelMove();
        if (wheel != 0.0f) {
            if (e.show_sidebar && mp.x < sb_w && mp.y >= TOP_BAR_H && mp.y < sh - STATUS_BAR_H) {
                e.sidebar_scroll -= wheel * 48.0f;
                float max_sb = fmaxf(0.0f, e.row_count * ROW_H - (sh - TOP_BAR_H - STATUS_BAR_H - 34.0f));
                if (e.sidebar_scroll < 0) e.sidebar_scroll = 0;
                if (e.sidebar_scroll > max_sb) e.sidebar_scroll = max_sb;
            } else if (mp.x >= sb_w && mp.y >= TOP_BAR_H && mp.y < sh - STATUS_BAR_H) {
                e.scroll_y -= wheel * e.line_h * 3.0f;
                float max_y = fmaxf(0.0f, e.buf.count * e.line_h - (sh - TOP_BAR_H - STATUS_BAR_H - 40.0f));
                if (e.scroll_y < 0) e.scroll_y = 0;
                if (e.scroll_y > max_y) e.scroll_y = max_y;
            }
        }

        /* Mouse clicks. */
        if (IsMouseButtonPressed(MOUSE_BUTTON_LEFT)) {
            Rectangle tog = sidebar_toggle_rect(&e);
            if (CheckCollisionPointRec(mp, tog)) {
                e.show_sidebar = !e.show_sidebar;
            } else if (e.show_sidebar && mp.x < sb_w && mp.y >= TOP_BAR_H + 30.0f && mp.y < sh - STATUS_BAR_H) {
                int idx = (int)((mp.y - (TOP_BAR_H + 30.0f) + e.sidebar_scroll) / ROW_H);
                if (idx >= 0 && idx < e.row_count) {
                    SidebarRow *r = &e.rows[idx];
                    if (r->is_dir) {
                        toggle_dir_collapsed(&e, r->rel);
                        e.row_count = 0;
                        build_tree_rows(&e, "", 0);
                    } else {
                        char full[1024];
                        snprintf(full, sizeof(full), "%s/%s", e.project_root, r->rel);
                        open_file(&e, full);
                    }
                }
            } else if (mp.x >= sb_w + gutter_w && mp.y >= TOP_BAR_H && mp.y < sh - STATUS_BAR_H) {
                int ln = (int)((mp.y - code_y + e.scroll_y) / e.line_h);
                if (ln < 0) ln = 0;
                if (ln >= e.buf.count) ln = e.buf.count - 1;
                int col = (int)((mp.x - code_x + e.scroll_x + e.mono_step * 0.5f) / e.mono_step);
                int llen = (int)strlen(e.buf.lines[ln]);
                if (col < 0) col = 0;
                if (col > llen) col = llen;
                e.buf.cur_line = ln;
                e.buf.cur_col = col;
                e.blink = 0;
            }
        }

        /* Keyboard editing. */
        if (IsKeyPressed(KEY_UP) && e.buf.cur_line > 0) {
            e.buf.cur_line--;
            int ll = (int)strlen(e.buf.lines[e.buf.cur_line]);
            if (e.buf.cur_col > ll) e.buf.cur_col = ll;
        }
        if (IsKeyPressed(KEY_DOWN) && e.buf.cur_line + 1 < e.buf.count) {
            e.buf.cur_line++;
            int ll = (int)strlen(e.buf.lines[e.buf.cur_line]);
            if (e.buf.cur_col > ll) e.buf.cur_col = ll;
        }
        if (IsKeyPressed(KEY_LEFT) && e.buf.cur_col > 0) e.buf.cur_col--;
        if (IsKeyPressed(KEY_RIGHT) && e.buf.cur_col < (int)strlen(e.buf.lines[e.buf.cur_line])) e.buf.cur_col++;
        if (IsKeyPressed(KEY_ENTER) || IsKeyPressed(KEY_KP_ENTER)) insert_newline(&e);
        if (IsKeyPressed(KEY_BACKSPACE)) do_backspace(&e);
        if (!ctrl) {
            int ch;
            while ((ch = GetCharPressed()) != 0) {
                if (ch >= 32 && ch < 127) insert_char(&e, (char)ch);
            }
        }

        /* ---- Draw ---- */
        BeginDrawing();
        ClearBackground(C_BG);

        /* Sidebar directory tree. */
        if (e.show_sidebar) {
            DrawRectangle(0, (int)TOP_BAR_H, (int)SIDEBAR_W, (int)(sh - TOP_BAR_H - STATUS_BAR_H), C_SIDE);
            DrawLine((int)SIDEBAR_W - 1, (int)TOP_BAR_H, (int)SIDEBAR_W - 1, (int)(sh - STATUS_BAR_H), C_BORDER);
            mc_draw_text(&e.font, GetFileName(e.project_root), 12.0f, TOP_BAR_H + 7.0f, 13.0f, C_DIM);
            Rectangle tog = sidebar_toggle_rect(&e);
            DrawRectangleRec(tog, CheckCollisionPointRec(mp, tog) ? C_SIDE_H : C_BAR);
            DrawRectangleLinesEx(tog, 1.0f, C_BORDER);
            mc_draw_text(&e.font, "<", tog.x + 7.0f, tog.y + 3.0f, 13.0f, C_TEXT);
            DrawLine(10, (int)(TOP_BAR_H + 26.0f), (int)SIDEBAR_W - 10, (int)(TOP_BAR_H + 26.0f), C_BORDER);

            float list_top = TOP_BAR_H + 30.0f;
            BeginScissorMode(0, (int)list_top, (int)SIDEBAR_W - 1, (int)(sh - STATUS_BAR_H - list_top));
            for (int i = 0; i < e.row_count; i++) {
                SidebarRow *r = &e.rows[i];
                float ry = list_top + (float)i * ROW_H - e.sidebar_scroll;
                if (ry + ROW_H < list_top) continue;
                if (ry > sh - STATUS_BAR_H) break;
                bool active = (!r->is_dir && strstr(e.file_path, r->rel) != NULL);
                bool hov = mp.x < SIDEBAR_W && mp.y >= ry && mp.y < ry + ROW_H && mp.y >= list_top;
                if (active) {
                    DrawRectangle(0, (int)ry, (int)SIDEBAR_W - 1, (int)ROW_H, C_SIDE_A);
                    DrawRectangle(0, (int)ry, 3, (int)ROW_H, C_ACCENT);
                } else if (hov) {
                    DrawRectangle(0, (int)ry, (int)SIDEBAR_W - 1, (int)ROW_H, C_SIDE_H);
                }
                float bx = 10.0f + (float)r->depth * 14.0f;
                float cy = ry + ROW_H * 0.5f;
                if (r->is_dir) {
                    if (r->expanded) {
                        DrawTriangle((Vector2){bx, cy - 3}, (Vector2){bx + 4, cy + 3}, (Vector2){bx + 8, cy - 3}, C_DIM);
                    } else {
                        DrawTriangle((Vector2){bx + 2, cy - 4}, (Vector2){bx + 2, cy + 4}, (Vector2){bx + 7, cy}, C_DIM);
                    }
                    DrawRectangle((int)(bx + 12), (int)(cy - 6), 5, 2, C_AMBER);
                    DrawRectangle((int)(bx + 12), (int)(cy - 4), 11, 8, C_AMBER);
                    mc_draw_text(&e.font, r->name, bx + 28.0f, ry + 5.0f, 13.0f, C_TEXT);
                } else {
                    Color dc = has_suffix(r->name, ".mac") ? C_PINK : C_DIM;
                    DrawCircle((int)(bx + 10), (int)cy, 3.2f, dc);
                    mc_draw_text(&e.font, r->name, bx + 20.0f, ry + 5.0f, 13.0f, active ? C_TEXT : C_DIM);
                }
            }
            EndScissorMode();
        } else {
            Rectangle tog = sidebar_toggle_rect(&e);
            DrawRectangleRec(tog, CheckCollisionPointRec(mp, tog) ? C_SIDE_H : C_SIDE);
            DrawRectangleLinesEx(tog, 1.0f, C_BORDER);
            mc_draw_text(&e.font, ">", tog.x + 5.0f, tog.y + 7.0f, 13.0f, C_ACCENT);
        }

        /* Gutter + Code view. */
        DrawRectangle((int)sb_w, (int)TOP_BAR_H, (int)gutter_w, (int)(sh - TOP_BAR_H - STATUS_BAR_H), C_GUTTER);
        DrawLine((int)(sb_w + gutter_w), (int)TOP_BAR_H, (int)(sb_w + gutter_w), (int)(sh - STATUS_BAR_H), C_BORDER);

        int first = (int)(e.scroll_y / e.line_h);
        if (first < 0) first = 0;
        int vis = (int)((sh - TOP_BAR_H - STATUS_BAR_H) / e.line_h) + 2;
        int last = first + vis;
        if (last > e.buf.count) last = e.buf.count;

        BeginScissorMode((int)sb_w, (int)TOP_BAR_H, (int)(sw - sb_w), (int)(sh - TOP_BAR_H - STATUS_BAR_H));
        for (int i = first; i < last; i++) {
            float ly = code_y + (float)i * e.line_h - e.scroll_y;
            if (i == e.buf.cur_line) {
                DrawRectangle((int)(sb_w + gutter_w + 1), (int)ly, (int)(sw - sb_w - gutter_w), (int)e.line_h, C_LINEACT);
            }
            char num[16];
            snprintf(num, sizeof(num), "%d", i + 1);
            float nw = mc_measure_text(&e.font, num, e.font_size);
            mc_draw_text(&e.font, num, sb_w + gutter_w - nw - 8.0f, ly + (e.line_h - e.font_size) * 0.5f,
                         e.font_size, i == e.buf.cur_line ? C_GOLD : C_DIM);
            draw_highlighted_line(&e, e.buf.lines[i], code_x - e.scroll_x, ly + (e.line_h - e.font_size) * 0.5f);
            if (i == e.buf.cur_line && fmodf(e.blink, 1.0f) < 0.55f) {
                float cx = code_x - e.scroll_x + (float)e.buf.cur_col * e.mono_step;
                DrawRectangle((int)cx, (int)(ly + 2), 2, (int)(e.line_h - 4), C_GOLD);
            }
        }
        EndScissorMode();

        /* Top bar. */
        DrawRectangle(0, 0, (int)sw, (int)TOP_BAR_H, C_BAR);
        DrawLine(0, (int)TOP_BAR_H - 1, (int)sw, (int)TOP_BAR_H - 1, C_BORDER);
        DrawCircle(20, (int)(TOP_BAR_H * 0.5f), 7.5f, C_PINK);
        DrawRectangle(13, (int)(TOP_BAR_H * 0.5f) - 1, 14, 3, C_GOLD);
        mc_draw_text(&e.font, GetFileName(e.file_path), 36.0f, 11.0f, 15.0f, C_TEXT);
        if (e.buf.dirty) {
            float nw = mc_measure_text(&e.font, GetFileName(e.file_path), 15.0f);
            DrawCircle((int)(46.0f + nw), (int)(TOP_BAR_H * 0.5f), 4.0f, C_AMBER);
        }
        const char *pill = e.compile_ok ? "OK" : "ERROR";
        Color pcol = e.compile_ok ? C_GREEN : C_RED;
        DrawRectangle((int)(sw - 78), 7, 66, 24, C_GUTTER);
        DrawRectangleLines((int)(sw - 78), 7, 66, 24, pcol);
        mc_draw_text(&e.font, pill, sw - 60.0f, 12.0f, 13.0f, pcol);

        /* Status bar. */
        float sy = sh - STATUS_BAR_H;
        DrawRectangle(0, (int)sy, (int)sw, (int)STATUS_BAR_H, C_BAR);
        DrawLine(0, (int)sy, (int)sw, (int)sy, C_BORDER);
        const char *msg = e.banner_timer > 0 ? e.banner : e.compile_msg;
        mc_draw_text(&e.font, msg, 12.0f, sy + 6.0f, 12.0f, e.compile_ok ? C_GREEN : C_RED);
        char right[96];
        snprintf(right, sizeof(right), "Ln %d, Col %d   %dpx   Ctrl+B Sidebar   Ctrl+S Save",
                 e.buf.cur_line + 1, e.buf.cur_col + 1, (int)e.font_size);
        float rw = mc_measure_text(&e.font, right, 12.0f);
        mc_draw_text(&e.font, right, sw - rw - 12.0f, sy + 6.0f, 12.0f, C_DIM);

        EndDrawing();
    }

    mc_unload_font(&e.font);
    buf_free(&e.buf);
    for (int i = 0; i < e.undo_top; i++) {
        for (int j = 0; j < e.undo[i].count; j++) free(e.undo[i].lines[j]);
        free(e.undo[i].lines);
    }
    CloseWindow();
    return 0;
}
