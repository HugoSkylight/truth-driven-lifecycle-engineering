---
name: "Surface Name"
description: "One-sentence design contract for this surface; the CSS custom properties remain the runtime source of truth."
colors:
  background: "#ffffff"
  foreground: "#111111"
  surface: "#ffffff"
  primary: "#2563eb"
  primaryForeground: "#ffffff"
  secondary: "#f1f5f9"
  secondaryForeground: "#0f172a"
  muted: "#f1f5f9"
  mutedForeground: "#64748b"
  border: "#e2e8f0"
  ring: "#2563eb"
  destructive: "#b91c1c"
  destructiveForeground: "#ffffff"
typography:
  title:
    fontFamily: "ui-sans-serif, system-ui, sans-serif"
    fontSize: "18px"
    fontWeight: "500"
    lineHeight: "1.5"
  body:
    fontFamily: "ui-sans-serif, system-ui, sans-serif"
    fontSize: "16px"
    fontWeight: "400"
    lineHeight: "1.5"
  label:
    fontFamily: "ui-sans-serif, system-ui, sans-serif"
    fontSize: "14px"
    fontWeight: "500"
    lineHeight: "1.5"
  mono:
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, monospace"
    fontSize: "14px"
    fontWeight: "400"
    lineHeight: "1.5"
rounded:
  sm: "4px"
  md: "6px"
  lg: "8px"
  xl: "12px"
  full: "9999px"
spacing:
  xs: "4px"
  sm: "8px"
  md: "12px"
  lg: "16px"
  xl: "24px"
  2xl: "32px"
components:
  buttonPrimary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.primaryForeground}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "{spacing.sm} {spacing.lg}"
    height: "36px"
  card:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.foreground}"
    rounded: "{rounded.lg}"
    padding: "{spacing.lg}"
  input:
    backgroundColor: "{colors.background}"
    textColor: "{colors.foreground}"
    typography: "{typography.body}"
    rounded: "{rounded.md}"
    padding: "{spacing.sm} {spacing.md}"
    height: "36px"
  navItem:
    backgroundColor: "transparent"
    textColor: "{colors.mutedForeground}"
    typography: "{typography.label}"
    rounded: "{rounded.md}"
    padding: "{spacing.sm} {spacing.md}"
---

## Overview

Who uses this surface, what it optimizes for, and which CSS file owns the runtime tokens.

## Colors

Semantic color roles, contrast notes, and which tokens are fill-only versus text-safe.

## Typography

Font stacks, base size, weights, and numeric or monospace usage.

## Layout

4px grid usage, page skeleton, icon sizing, and interaction invariants.

## Elevation & Depth

Border-first layering and the single allowed shadow, if any.

## Shapes

Radius scale and where each step applies.

## Components

Component entries use only official `DESIGN.md` component properties (`backgroundColor`, `textColor`, `typography`, `rounded`, `padding`, `size`, `height`, `width`); borders, focus rings, and elevation live in prose sections above.

## Do's and Don'ts

Do: state the surface-specific habits to keep.

Don't: state the surface-specific constraints that must not regress.
