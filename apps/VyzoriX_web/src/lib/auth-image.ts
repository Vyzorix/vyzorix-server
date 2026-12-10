import astral from '@/assets/auth/astral-aurora.jpg';
import obsidian from '@/assets/auth/obsidian-glass.jpg';
import volcanic from '@/assets/auth/volcanic-core.jpg';
import quantum from '@/assets/auth/quantum-void.jpg';
import wolf from '@/assets/auth/black-wolf.jpg';

export const AUTH_IMAGES = {
  astral: astral,
  obsidian: obsidian,
  volcanic: volcanic,
  quantum: quantum,
  wolf: wolf,
} as const;

export type AuthImageId = keyof typeof AUTH_IMAGES;

export const authHero: string = AUTH_IMAGES.wolf;
