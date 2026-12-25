#include "mc_font.h"
#include <stdio.h>
#include <sys/stat.h>

static const char *MONO_CANDIDATES[] = {
    "/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Regular.ttf",
    "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
    "/usr/share/fonts/truetype/liberation/LiberationMono-Regular.ttf",
    "/usr/share/fonts/truetype/ubuntu/UbuntuMono-R.ttf",
    "/usr/share/fonts/truetype/noto/NotoSansMono-Regular.ttf",
    "/usr/share/fonts/truetype/freefont/FreeMono.ttf",
    "/usr/share/fonts/TTF/JetBrainsMono-Regular.ttf",
    "/usr/share/fonts/TTF/DejaVuSansMono.ttf",
    "/System/Library/Fonts/Menlo.ttc",
    "/System/Library/Fonts/Monaco.ttf",
    NULL
};

static const char *UI_CANDIDATES[] = {
    "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
    "/usr/share/fonts/truetype/liberation/LiberationSans-Regular.ttf",
    "/usr/share/fonts/truetype/ubuntu/Ubuntu-R.ttf",
    "/usr/share/fonts/truetype/noto/NotoSans-Regular.ttf",
    "/usr/share/fonts/truetype/freefont/FreeSans.ttf",
    "/usr/share/fonts/TTF/DejaVuSans.ttf",
    "/usr/share/fonts/truetype/jetbrains-mono/JetBrainsMono-Regular.ttf",
    "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf",
    NULL
};

static bool file_exists(const char *path) {
    struct stat st;
    return stat(path, &st) == 0;
}

static MCFont load_from_list(const char **candidates, float spacing) {
    MCFont out = {0};
    out.spacing = spacing;
    for (int i = 0; candidates[i] != NULL; i++) {
        if (!file_exists(candidates[i])) {
            continue;
        }
        Font f = LoadFontEx(candidates[i], 48, NULL, 0);
        if (f.texture.id != 0 && f.baseSize > 0) {
            GenTextureMipmaps(&f.texture);
            SetTextureFilter(f.texture, TEXTURE_FILTER_TRILINEAR);
            out.font = f;
            out.custom = true;
            return out;
        }
    }
    out.font = GetFontDefault();
    out.custom = false;
    return out;
}

MCFont mc_load_mono_font(void) {
    return load_from_list(MONO_CANDIDATES, 0.4f);
}

MCFont mc_load_ui_font(void) {
    return load_from_list(UI_CANDIDATES, 0.35f);
}

void mc_unload_font(MCFont *f) {
    if (f && f->custom && f->font.texture.id != 0) {
        UnloadFont(f->font);
        f->custom = false;
    }
}

void mc_draw_text(const MCFont *f, const char *text, float x, float y, float size, Color col) {
    if (!text || text[0] == '\0') return;
    if (f && f->custom) {
        DrawTextEx(f->font, text, (Vector2){x, y}, size, f->spacing, col);
    } else {
        DrawText(text, (int)x, (int)y, (int)size, col);
    }
}

float mc_measure_text(const MCFont *f, const char *text, float size) {
    if (!text || text[0] == '\0') return 0.0f;
    if (f && f->custom) {
        return MeasureTextEx(f->font, text, size, f->spacing).x;
    }
    return (float)MeasureText(text, (int)size);
}
