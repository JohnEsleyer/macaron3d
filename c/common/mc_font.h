#ifndef MC_FONT_H
#define MC_FONT_H

#include <stdbool.h>
#include <raylib.h>

typedef struct {
    Font font;
    bool custom;
    float spacing;
} MCFont;

/* Loads a smooth anti-aliased TrueType font at high base resolution (48px)
 * with mipmaps and trilinear filtering so text stays crisp at every size. */
MCFont mc_load_mono_font(void);
MCFont mc_load_ui_font(void);
void mc_unload_font(MCFont *f);

void mc_draw_text(const MCFont *f, const char *text, float x, float y, float size, Color col);
float mc_measure_text(const MCFont *f, const char *text, float size);

#endif /* MC_FONT_H */
