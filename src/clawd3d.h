#pragma once

#include <Arduino.h>
#include <math.h>

#include "globals.h"
#include "capture.h"
#include "offline_ind.h"

#include "shapoco/gfx3d/gfx3d.hpp"

namespace clawd3d {

namespace g2 = shapoco::gfx2d;
namespace g3 = shapoco::gfx3d;

static constexpr int SCREEN_W = 240;
static constexpr int SCREEN_H = 320;
static constexpr int REGION_Y0 = 64;
static constexpr int REGION_Y1 = 216;
static constexpr int STRIP_ROWS = 16;
static constexpr int ARENA_BYTES = 24 * 1024;
static constexpr int POSE_COUNT = 19;
static constexpr float kPi = 3.14159265358979f;
static constexpr float TAU = 2.0f * kPi;
static constexpr float ORBIT_RAD_PER_PX = 0.011f;
static constexpr float ORBIT_PITCH_LIMIT = 1.35f;
static constexpr unsigned long ORBIT_IDLE_MS = 12000;
static constexpr float ORBIT_SMOOTH_RATE = 8.0f;
static constexpr float ORBIT_RETURN_RATE = 1.0f;

// Full-strength amber: the CYD panel shows mixed shades such as salmon as pink.
static const g3::Material MAT_BODY = {
    {1.0f, 0.706f, 0.08f, 1.0f}, {1.0f, 0.706f, 0.08f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};
static const g3::Material MAT_OFFLINE = {
    {0.48f, 0.48f, 0.48f, 1.0f}, {0.48f, 0.48f, 0.48f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};
static const g3::Material MAT_EYE = {
    {0.0f, 0.0f, 0.0f, 1.0f}, {0.0f, 0.0f, 0.0f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};
static const g3::Material MAT_BAR_AMBER = {
    {1.0f, 0.706f, 0.08f, 1.0f}, {1.0f, 0.706f, 0.08f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};
static const g3::Material MAT_BAR_WEEKLY = {
    {1.0f, 0.706f, 0.08f, 1.0f}, {1.0f, 0.706f, 0.08f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};
static const g3::Material MAT_BAR_GREY = {
    {0.49f, 0.49f, 0.49f, 1.0f}, {0.49f, 0.49f, 0.49f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};
static const g3::Material MAT_Z = {
    {0.82f, 0.80f, 0.74f, 1.0f}, {0.82f, 0.80f, 0.74f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};
static const g3::Material MAT_HEADPHONE = {
    {0.42f, 0.44f, 0.50f, 1.0f}, {0.42f, 0.44f, 0.50f, 1.0f}, nullptr,
    g3::BlendMode::NONE, 0, 0, 0, 0};

struct PoseParams {
  float period;
  float bobAmp, bobFreq, bobPhase;
  float yawCenter, yawAmp, yawFreq;
  float pitchCenter, pitchAmp, pitchFreq;
  float rollAmp, rollFreq, rollPhase;
  float legAmp, legFreq;
  float blinkPeriod, blinkOffset, blinkWidth;
  int lidMode;
  float spinTurns;
};

static const PoseParams POSES[POSE_COUNT] = {
    {2.0f, 0.55f, 1, 0, 0.20f, 0.22f, 1, 0.05f, 0.05f, 1, 0.08f, 1, 0, 0.14f, 1, 4.0f, 0.30f, 0.028f, 0},
    {3.0f, 0.18f, 1, 0, 0.20f, 0.32f, 1, 0.05f, 0.02f, 1, 0.16f, 1, 0, 0.06f, 1, 4.0f, 0.55f, 0.028f, 0},
    {6.0f, 0.10f, 1, 0, 0.15f, 0.03f, 1, 0.08f, 0.00f, 1, 0.05f, 1, 0.5f, 0.015f, 1, 6.0f, 0.5f, 0.05f, 1},
    {3.0f, 0.85f, 1, 0, 0.20f, 0.08f, 2, 0.00f, 0.06f, 2, 0.04f, 1, 0, 0.12f, 2, 3.0f, 0.8f, 0.03f, 4},
    {5.0f, 0.42f, 1, 0, 0.20f, 0.14f, 1, 0.05f, 0.035f, 1, 0.035f, 1, 0.9f, 0.07f, 1, 5.0f, 0.62f, 0.06f, 2},
    {5.0f, 0.42f, 1, 0, 0.20f, 0.14f, 1, 0.05f, 0.035f, 1, 0.035f, 1, 0.9f, 0.07f, 1, 2.5f, 0.40f, 0.045f, 0},
    {6.0f, 0.18f, 1, 0, 0.20f, 0.06f, 1, 0.05f, 0.015f, 1, 0.02f, 1, 0.9f, 0.03f, 1, 5.0f, 0.62f, 0.028f, 0},
    {5.0f, 0.20f, 1, 0, 0.20f, 0.45f, 1, 0.05f, 0.02f, 1, 0.03f, 1, 0.9f, 0.04f, 1, 3.5f, 0.7f, 0.035f, 0},
    {4.0f, 0.12f, 1, 0, 0.15f, 0.10f, 1, -0.06f, 0.05f, 1, 0.12f, 1, 0.9f, 0.03f, 1, 3.0f, 0.6f, 0.035f, 0},
    {1.5f, 0.50f, 1, 0, 0.20f, 0.25f, 1, 0.05f, 0.05f, 1, 0.10f, 1, 0, 0.18f, 1, 3.0f, 0.4f, 0.03f, 0},
    {2.5f, 0.25f, 1, 0, 0.20f, 0.35f, 1, 0.05f, 0.03f, 1, 0.18f, 1, 0, 0.10f, 1, 3.5f, 0.3f, 0.03f, 0},
    {2.0f, 0.35f, 2, 0, 0.20f, 0.30f, 1, 0.05f, 0.04f, 1, 0.12f, 2, 0.4f, 0.16f, 2, 2.5f, 0.6f, 0.03f, 0},
    {1.2f, 0.12f, 3, 0, 0.20f, 0.06f, 1, 0.12f, 0.02f, 2, 0.02f, 1, 0, 0.05f, 1, 2.0f, 0.5f, 0.04f, 0},
    {3.0f, 0.30f, 1, 0, 0.20f, 0.12f, 1, 0.05f, 0.03f, 1, 0.08f, 1, 0, 0.08f, 1, 3.0f, 0.50f, 0.035f, 0, 0},
    {6.0f, 0.08f, 1, 0, 0.15f, 0.03f, 1, 0.08f, 0.00f, 1, 0.05f, 1, 0.5f, 0.015f, 1, 6.0f, 0.50f, 0.05f, 1, 0},
    {1.6f, 0.12f, 1, 0, 0.20f, 0.06f, 1, -0.10f, 0.04f, 1, 0.03f, 1, 0, 0.10f, 2, 4.0f, 0.50f, 0.03f, 0, 0},
    {2.0f, 0.22f, 1, 0, 0.20f, 0.10f, 1, 0.05f, 0.03f, 1, 0.06f, 1, 0, 0.12f, 1, 2.5f, 0.40f, 0.04f, 0, 0},
    {4.0f, 0.25f, 1, 0, 0.00f, 0.05f, 1, 0.05f, 0.03f, 1, 0.04f, 1, 0, 0.10f, 1, 4.0f, 0.50f, 0.03f, 0, 1.0f},
    {2.0f, 0.30f, 1, 0, 0.20f, 0.15f, 1, 0.05f, 0.04f, 1, 0.10f, 1, 0, 0.12f, 1, 3.0f, 0.40f, 0.04f, 0, 0},
};

alignas(8) static uint8_t arena[ARENA_BYTES];
alignas(4) static uint16_t stripBuf[SCREEN_W * STRIP_ROWS];
static g3::Graphics3D g3d;
static bool inited = false;
static bool failed = false;
static uint8_t lastAnim = 0xff;
static unsigned long animStart = 0;
static float userYaw = 0.0f;
static float userPitch = 0.0f;
static float shownYaw = 0.0f;
static float shownPitch = 0.0f;
static unsigned long lastOrbitTouchMs = 0;
static unsigned long lastOrbitStepMs = 0;

inline bool init() {
  if (inited) return true;
  if (failed) return false;
  g3::Config cfg = g3::defaultConfig(SCREEN_W, SCREEN_H, arena, sizeof(arena));
  cfg.spanCapacity = 96;
  g3d.init(cfg);
  if (!g3d.isInitialized()) {
    failed = true;
    return false;
  }
  g3d.setPerspectiveProjection(28.0f * kPi / 180.0f,
                               (float)SCREEN_W / (float)SCREEN_H, 0.3f, 120.0f);
  g3d.setClearColor({0.0f, 0.0f, 0.0f, 1.0f});
  inited = true;
  return true;
}

inline bool available() { return init(); }

inline float wrapAngle(float a) {
  a = fmodf(a + kPi, TAU);
  if (a < 0.0f) a += TAU;
  return a - kPi;
}

// Drag deltas in screen pixels: the mascot follows the finger.
inline void dragOrbit(int dx, int dy) {
  if (dx == 0 && dy == 0) return;
  userYaw = wrapAngle(userYaw + dx * ORBIT_RAD_PER_PX);
  userPitch += dy * ORBIT_RAD_PER_PX;
  if (userPitch > ORBIT_PITCH_LIMIT) userPitch = ORBIT_PITCH_LIMIT;
  if (userPitch < -ORBIT_PITCH_LIMIT) userPitch = -ORBIT_PITCH_LIMIT;
  lastOrbitTouchMs = animNow();
}

inline void stepOrbit(unsigned long nowMs) {
  if (lastOrbitStepMs == 0) lastOrbitStepMs = nowMs;
  float dt = (float)(nowMs - lastOrbitStepMs) * 0.001f;
  lastOrbitStepMs = nowMs;
  if (dt < 0.0f) dt = 0.0f;
  if (dt > 0.25f) dt = 0.25f;
  if (nowMs - lastOrbitTouchMs > ORBIT_IDLE_MS) {
    float decay = expf(-dt * ORBIT_RETURN_RATE);
    userYaw *= decay;
    userPitch *= decay;
  }
  float k = 1.0f - expf(-dt * ORBIT_SMOOTH_RATE);
  shownYaw += wrapAngle(userYaw - shownYaw) * k;
  shownPitch += (userPitch - shownPitch) * k;
}

inline void seamFront(float cx, float cy, float w, float h) {
  g3d.pushState();
  g3d.translate(cx, cy, 2.02f);
  g3d.rotate(kPi * 0.5f, 1, 0, 0);
  g3d.putPlane({0, 0, 0}, w, h);
  g3d.popState();
}

inline void seamSideX(int sign, float x, float yc, float zc, float lenY,
                      float lenZ) {
  g3d.pushState();
  g3d.translate(x, yc, zc);
  g3d.rotate(sign > 0 ? -kPi * 0.5f : kPi * 0.5f, 0, 0, 1);
  g3d.putPlane({0, 0, 0}, lenY, lenZ);
  g3d.popState();
}

inline void seamBottom(float cx, float y, float cz, float lenX, float lenZ) {
  g3d.pushState();
  g3d.translate(cx, y, cz);
  g3d.rotate(kPi, 1, 0, 0);
  g3d.putPlane({0, 0, 0}, lenX, lenZ);
  g3d.popState();
}

inline void seamBack(float cx, float cy, float w, float h) {
  g3d.pushState();
  g3d.translate(cx, cy, -2.02f);
  g3d.rotate(-kPi * 0.5f, 1, 0, 0);
  g3d.putPlane({0, 0, 0}, w, h);
  g3d.popState();
}

inline void bodySeams() {
  const float th = 0.10f;
  for (int i = 1; i < 12; i++) seamFront(-6.0f + i, 0.0f, th, 8.0f);
  for (int j = 1; j < 8; j++) seamFront(0.0f, -4.0f + j, 12.0f, th);
  seamFront(-7.0f, -1.0f, th, 2.0f);
  seamFront(-7.0f, -1.0f, 2.0f, th);
  seamFront(7.0f, -1.0f, th, 2.0f);
  seamFront(7.0f, -1.0f, 2.0f, th);
  seamFront(-6.0f, -1.0f, th, 2.0f);
  seamFront(6.0f, -1.0f, th, 2.0f);
  for (int i = 1; i < 12; i++) seamBack(-6.0f + i, 0.0f, th, 8.0f);
  for (int j = 1; j < 8; j++) seamBack(0.0f, -4.0f + j, 12.0f, th);
  seamBack(-7.0f, -1.0f, th, 2.0f);
  seamBack(-7.0f, -1.0f, 2.0f, th);
  seamBack(7.0f, -1.0f, th, 2.0f);
  seamBack(7.0f, -1.0f, 2.0f, th);
  seamBack(-6.0f, -1.0f, th, 2.0f);
  seamBack(6.0f, -1.0f, th, 2.0f);
  for (int j = 1; j < 8; j++) {
    seamSideX(1, 6.02f, -4.0f + j, 0.0f, th, 4.0f);
    seamSideX(-1, -6.02f, -4.0f + j, 0.0f, th, 4.0f);
  }
  for (int i = 1; i < 12; i++) seamBottom(-6.0f + i, -4.02f, 0.0f, th, 4.0f);
  seamSideX(-1, -8.02f, -1.0f, 0.0f, th, 4.0f);
  seamSideX(1, 8.02f, -1.0f, 0.0f, th, 4.0f);
  seamBottom(-7.0f, -2.02f, 0.0f, th, 4.0f);
  seamBottom(7.0f, -2.02f, 0.0f, th, 4.0f);
}

inline float lidAmount(const PoseParams &p, float t, int eye) {
  if (p.lidMode == 1) return 1.0f;
  if (p.lidMode == 4) return 0.0f;
  // A wink: the left eye stays open while the right eye closes once per period.
  if (p.lidMode == 2 && eye == 0) return 0.0f;
  if (p.lidMode == 3 && eye == 0) return 1.0f;
  float ph = p.blinkPeriod > 0 ? fmodf(t / p.blinkPeriod, 1.0f) : 0.0f;
  float d = fabsf(ph - p.blinkOffset) / p.blinkWidth;
  return d < 1.0f ? 1.0f - d : 0.0f;
}

inline void drawProps(int anim, float t, const PoseParams &p,
                      const g3::Material &coralMat) {
  if (anim == 13) {
    float wave = -0.35f + 0.40f * sinf(TAU * t / (p.period * 0.5f));
    g3d.pushState();
    g3d.translate(7.0f, 0.0f, 0.0f);
    g3d.rotate(wave, 0, 0, 1);
    g3d.setMaterial(coralMat);
    g3d.putCube({0, 0.48f, 0}, {0.96f, 0.96f, 4.0f});
    g3d.putCube({0, 1.52f, 0}, {0.96f, 0.96f, 4.0f});
    g3d.popState();
  } else if (anim == 14) {
    g3d.setMaterial(MAT_Z);
    for (int k = 0; k < 3; k++) {
      float ph = fmodf(t / p.period + (float)k / 3.0f, 1.0f);
      float x = 4.2f + 2.0f * ph;
      float y = 2.2f + 3.0f * ph;
      float sc = 1.05f - 0.45f * ph;
      g3d.pushState();
      g3d.translate(x, y, 2.45f);
      g3d.scale(sc, sc, sc);
      g3d.putCube({0, 0.35f, 0}, {0.9f, 0.16f, 0.5f});
      g3d.putCube({0, -0.35f, 0}, {0.9f, 0.16f, 0.5f});
      g3d.pushState();
      g3d.rotate(0.61f, 0, 0, 1);
      g3d.putCube({0, 0, 0.02f}, {0.88f, 0.16f, 0.5f});
      g3d.popState();
      g3d.popState();
    }
  } else if (anim == 15) {
    for (int k = 0; k < 3; k++) {
      float ph = fmodf(t / p.period + (float)k / 3.0f, 1.0f);
      float x = -3.5f + 3.5f * k;
      float y = 4.6f + 0.9f * (4.0f * ph * (1.0f - ph));
      g3d.setMaterial(k == 0 ? MAT_BAR_AMBER : k == 1 ? MAT_BAR_WEEKLY : MAT_Z);
      g3d.putCube({x, y, 0.2f}, {0.55f, 0.55f, 0.55f});
    }
  } else if (anim == 16) {
    g3d.setMaterial(MAT_HEADPHONE);
    g3d.putCube({-6.6f, 2.3f, 0.8f}, {0.9f, 1.8f, 1.4f});
    g3d.putCube({6.6f, 2.3f, 0.8f}, {0.9f, 1.8f, 1.4f});
    g3d.putCube({0, 4.85f, 0.8f}, {11.9f, 0.55f, 0.8f});
  } else if (anim == 18) {
    for (int i = 0; i < 5; i++) {
      float ph = sinf(TAU * t / p.period * 2.0f + i * 1.2f);
      float h = 0.30f + 0.25f * (0.5f + 0.5f * ph);
      float x = -5.2f + i * 2.6f;
      g3d.setMaterial((i & 1) ? MAT_BAR_AMBER : MAT_BAR_WEEKLY);
      g3d.putCube({x, -5.9f - h * 0.5f, 2.5f}, {0.85f, h, 1.2f});
    }
  }
}

inline void buildScene(int anim, float t) {
  const PoseParams &p = POSES[anim];
  const bool online = offline_ind::state() == offline_ind::ONLINE;
  const g3::Material &orangeMat = online ? MAT_BODY : MAT_OFFLINE;
  const g3::Material &seamMat = MAT_EYE;
  float a = TAU * t / p.period;

  float posY = p.bobAmp * sinf(a * p.bobFreq + p.bobPhase);
  float yaw = p.yawCenter + p.yawAmp * sinf(a * p.yawFreq) +
              p.spinTurns * TAU * t / p.period + shownYaw;
  float pitch = p.pitchCenter + p.pitchAmp * cosf(a * p.pitchFreq) + shownPitch;
  float roll = p.rollAmp * sinf(a * p.rollFreq + p.rollPhase);

  g3d.beginScene();
  g3d.setClearColor({0.0f, 0.0f, 0.0f, 1.0f});
  g3d.loadIdentity();
  g3d.lookAt({-18.5f, -8.4f, 57.1f}, {-0.33f, -2.46f, 0.0f});
  g3d.enableParallelLight({0.30f, -0.45f, -0.84f}, {0.32f, 0.32f, 0.33f, 1.0f});
  g3d.enableEnvironmentLight({0.73f, 0.73f, 0.74f, 1.0f});

  g3d.pushState();
  g3d.translate(0, posY, 0);
  g3d.rotate(pitch, 1, 0, 0);
  g3d.rotate(yaw, 0, 1, 0);
  g3d.pushState();
  g3d.rotate(roll, 0, 0, 1);

  g3d.setMaterial(orangeMat);
  g3d.putCube({0, 0, 0}, {12, 8, 4});
  g3d.putCube({-7, -1, 0}, {2, 2, 4});
  g3d.putCube({7, -1, 0}, {2, 2, 4});

  g3d.setMaterial(seamMat);
  bodySeams();

  static const float legX[4] = {-4.5f, -2.5f, 2.5f, 4.5f};
  for (int i = 0; i < 4; i++) {
    float lx = p.legAmp * sinf(a * p.legFreq + i * 0.8f);
    g3d.pushState();
    g3d.translate(legX[i], -4.0f, 0);
    g3d.rotate(lx, 1, 0, 0);
    g3d.setMaterial(orangeMat);
    g3d.putCube({0, -1.0f, 0}, {0.96f, 1.92f, 4});
    g3d.setMaterial(seamMat);
    seamFront(0.0f, -1.0f, 0.96f, 0.10f);
    seamBack(0.0f, -1.0f, 0.96f, 0.10f);
    seamSideX(1, 0.50f, -1.0f, 0.0f, 0.10f, 4.0f);
    seamSideX(-1, -0.50f, -1.0f, 0.0f, 0.10f, 4.0f);
    g3d.popState();
  }

  g3d.setMaterial(MAT_EYE);
  static const float eyeX[2] = {-3.5f, 3.5f};
  static const float eyeY[2] = {1.5f, 0.5f};
  for (int ex = 0; ex < 2; ex++) {
    for (int ey = 0; ey < 2; ey++) {
      g3d.pushState();
      g3d.translate(eyeX[ex], eyeY[ey], 2.045f);
      g3d.rotate(kPi * 0.5f, 1, 0, 0);
      g3d.putPlane({0, 0, 0}, 0.96f, 0.96f);
      g3d.popState();
    }
  }

  g3d.setMaterial(orangeMat);
  for (int e = 0; e < 2; e++) {
    float b = lidAmount(p, t, e);
    if (b > 0.001f) {
      g3d.pushState();
      g3d.translate(e == 0 ? -3.5f : 3.5f, 2.0f, 2.07f);
      g3d.rotate(kPi * 0.5f, 1, 0, 0);
      g3d.scale(1.0f, 1.0f, b);
      g3d.putPlane({0, 0, 1.02f}, 1.04f, 2.04f);
      g3d.popState();
    }
  }

  drawProps(anim, t, p, orangeMat);

  g3d.popState();
  g3d.popState();
  g3d.endScene();
}

inline bool render(uint8_t anim, unsigned long nowMs) {
  if (!init()) return false;
  if (anim >= POSE_COUNT) anim = 0;
  if (anim != lastAnim) {
    lastAnim = anim;
    animStart = nowMs;
  }
  g3d.setPerspectiveProjection(28.0f * kPi / 180.0f,
                               (float)SCREEN_W / (float)SCREEN_H, 0.3f, 120.0f);
  stepOrbit(nowMs);
  buildScene(anim, (nowMs - animStart) * 0.001f);

  g3d.beginRender();
  for (int y = REGION_Y0; y < REGION_Y1; y += STRIP_ROWS) {
    int rows = REGION_Y1 - y;
    if (rows > STRIP_ROWS) rows = STRIP_ROWS;
    g2::Surface surface =
        g2::makeSurface(g2::PixelFormat::RGB565_SWAPPED, SCREEN_W, rows, stripBuf);
    g3d.render(0, 0, (int16_t)y, (int16_t)SCREEN_W, (int16_t)rows, surface);
    capture::pushImage(0, y, SCREEN_W, rows, stripBuf);
  }
  g3d.endRender();
  return true;
}

inline void barRow(float yPx, int filled, const g3::Material &fillMat,
                   bool offline) {
  float yw = (160.0f - yPx) / 12.0f;
  for (int i = 0; i < 20; i++) {
    bool lit = !offline && i < filled;
    g3d.setMaterial(lit ? fillMat : MAT_BAR_GREY);
    float lx = ((43.5f + i * 8.0f) - 120.0f) / 12.0f;
    g3d.pushState();
    g3d.translate(lx, yw, 0);
    g3d.rotate(-0.42f, 0, 1, 0);
    g3d.rotate(0.30f, 1, 0, 0);
    g3d.putCube({0, 0, 0}, {0.38f, 0.38f, 0.66f});
    g3d.popState();
  }
}

inline bool renderBars(int session, int weekly, bool offline) {
  if (!init()) return false;
  if (session < 0) session = 0;
  if (session > 100) session = 100;
  if (weekly < 0) weekly = 0;
  if (weekly > 100) weekly = 100;

  g3d.beginScene();
  g3d.setClearColor({0.0f, 0.0f, 0.0f, 1.0f});
  g3d.loadIdentity();
  g3d.lookAt({0.0f, 0.0f, 50.0f}, {0.0f, 0.0f, 0.0f});
  g3d.setOrthographicProjection(-120.0f / 12.0f, 120.0f / 12.0f,
                                -160.0f / 12.0f, 160.0f / 12.0f, 1.0f, 100.0f);
  g3d.enableParallelLight({0.30f, -0.45f, -0.84f}, {0.62f, 0.62f, 0.62f, 1.0f});
  g3d.enableEnvironmentLight({0.48f, 0.48f, 0.48f, 1.0f});
  barRow(236.0f, session * 20 / 100, MAT_BAR_AMBER, offline);
  barRow(272.0f, weekly * 20 / 100, MAT_BAR_WEEKLY, offline);
  g3d.endScene();

  g3d.beginRender();
  static const int16_t bandY[2] = {230, 266};
  for (int b = 0; b < 2; b++) {
    g2::Surface s = g2::makeSurface(g2::PixelFormat::RGB565_SWAPPED, 168, 12, stripBuf);
    g3d.render(0, 36, bandY[b], 168, 12, s);
    capture::pushImage(36, bandY[b], 168, 12, stripBuf);
  }
  g3d.endRender();
  return true;
}

}  // namespace clawd3d
