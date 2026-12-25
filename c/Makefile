CC      ?= cc
CFLAGS  ?= -O2 -std=c99 -Wall -Wextra -Icommon

# Auto-detect system raylib via pkg-config first.
RAYLIB_CFLAGS := $(shell pkg-config --cflags raylib 2>/dev/null)
RAYLIB_LIBS   := $(shell pkg-config --libs raylib 2>/dev/null)

# Fallback: reuse the headers and bundled shared library shipped with raylib-go.
ifeq ($(strip $(RAYLIB_LIBS)),)
ifneq ($(strip $(RAYLIB_DIR)),)
RAYLIB_CFLAGS := -I$(RAYLIB_DIR)/include -I$(RAYLIB_DIR)
RAYLIB_LIBS   := -L$(RAYLIB_DIR)/lib -L$(RAYLIB_DIR) -Wl,-rpath,$(abspath $(RAYLIB_DIR)) -lraylib -lm -lpthread -ldl -lrt -lX11
else
RAYLIB_PKG := $(shell go list -m -f '{{.Dir}}' github.com/gen2brain/raylib-go/raylib 2>/dev/null)
UNAME_S    := $(shell uname -s 2>/dev/null)
UNAME_M    := $(shell uname -m 2>/dev/null)
ifeq ($(UNAME_S),Linux)
  ifeq ($(UNAME_M),aarch64)
    RAYLIB_TAR := raylib-6.0_linux_arm64.tar.gz
    RAYLIB_SO  := libraylib.so.6.0.0
  else
    RAYLIB_TAR := raylib-6.0_linux_amd64.tar.gz
    RAYLIB_SO  := libraylib.so.6.0.0
  endif
  RAYLIB_LINK := -lm -lpthread -ldl -lrt -lX11
endif
ifeq ($(UNAME_S),Darwin)
  RAYLIB_TAR := raylib-6.0_macos.tar.gz
  RAYLIB_SO  := libraylib.6.0.0.dylib
  RAYLIB_LINK := -framework CoreVideo -framework IOKit -framework Cocoa -framework GLUT -framework OpenGL
endif
RAYLIB_LOCAL := $(CURDIR)/.raylib
ifneq ($(strip $(RAYLIB_TAR)),)
$(shell mkdir -p $(RAYLIB_LOCAL) && { [ -f $(RAYLIB_LOCAL)/$(RAYLIB_SO) ] || tar -xzf "$(RAYLIB_PKG)/libs/$(RAYLIB_TAR)" -C $(RAYLIB_LOCAL); } && cp -f "$(RAYLIB_PKG)/raylib.h" "$(RAYLIB_PKG)/raymath.h" "$(RAYLIB_PKG)/rlgl.h" "$(RAYLIB_LOCAL)/" 2>/dev/null; ln -sf $(RAYLIB_SO) $(RAYLIB_LOCAL)/libraylib.so 2>/dev/null; soname=$$(readelf -d "$(RAYLIB_LOCAL)/$(RAYLIB_SO)" 2>/dev/null | sed -n 's/.*SONAME.*\[\(.*\)\].*/\1/p'); [ -z "$$soname" ] || ln -sf $(RAYLIB_SO) "$(RAYLIB_LOCAL)/$$soname" 2>/dev/null; true)
RAYLIB_CFLAGS := -I$(RAYLIB_LOCAL)
RAYLIB_LIBS   := -L$(RAYLIB_LOCAL) -Wl,-rpath,$(RAYLIB_LOCAL) -lraylib $(RAYLIB_LINK)
else
RAYLIB_LIBS   := -lraylib -lGL -lm -lpthread -ldl -lrt -lX11
endif
endif
endif

COMMON_SRC := common/mc_font.c common/mc_json.c

.PHONY: all clean check-raylib

all: check-raylib bin/macaron-code-c bin/macaron-uv-c

check-raylib:
	@printf '#include <raylib.h>\nint main(void){return 0;}\n' | $(CC) $(RAYLIB_CFLAGS) -x c - -o /dev/null 2>/dev/null || { \
		echo "error: raylib C headers not found."; \
		echo "Install libraylib-dev (e.g. sudo apt install libraylib-dev), pass RAYLIB_DIR=/path/to/raylib, or keep raylib-go in the module cache."; \
		exit 1; \
	}

bin:
	mkdir -p bin

bin/macaron-code-c: bin macaron-code/main.c $(COMMON_SRC) common/mc_font.h common/mc_json.h
	$(CC) $(CFLAGS) $(RAYLIB_CFLAGS) macaron-code/main.c $(COMMON_SRC) -o $@ $(RAYLIB_LIBS)

bin/macaron-uv-c: bin macaron-uv/main.c $(COMMON_SRC) common/mc_font.h common/mc_json.h
	$(CC) $(CFLAGS) $(RAYLIB_CFLAGS) macaron-uv/main.c $(COMMON_SRC) -o $@ $(RAYLIB_LIBS)

clean:
	rm -rf bin
