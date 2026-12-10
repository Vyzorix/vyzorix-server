import { css, cx } from '@emotion/css';
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { Icon, type IconName } from '@vyzorix/ui';
import { T, fadeUp, marqueeHalf, reduceMotion } from './landing-theme';

export function Container({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cx(styles.container, className)}>{children}</div>;
}

export function Section({
  id,
  children,
  tone = 'white',
  className,
  ariaLabel,
}: {
  id?: string;
  children: ReactNode;
  tone?: 'white' | 'canvas' | 'soft';
  className?: string;
  ariaLabel?: string;
}) {
  return (
    <section
      id={id}
      aria-label={ariaLabel}
      className={cx(styles.section, tone === 'canvas' && styles.sectionCanvas, tone === 'soft' && styles.sectionSoft, className)}
    >
      {children}
    </section>
  );
}

export function Reveal({ children, delay = 0, className }: { children: ReactNode; delay?: number; className?: string }) {
  const ref = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (typeof IntersectionObserver === 'undefined' || typeof window === 'undefined') {
      setVisible(true);
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            setVisible(true);
            observer.disconnect();
          }
        }
      },
      { rootMargin: '0px 0px -8% 0px', threshold: 0.08 },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  return (
    <div
      ref={ref}
      data-reveal=""
      className={cx(styles.reveal, visible && styles.revealVisible, className)}
      style={{ transitionDelay: `${delay}ms` }}
    >
      {children}
    </div>
  );
}

type HeadingSize = 'display' | 'xl' | 'lg' | 'md' | 'sm';

export function Heading({
  as: Tag = 'h2',
  size = 'xl',
  id,
  children,
  className,
  style,
}: {
  as?: 'h1' | 'h2' | 'h3' | 'h4';
  size?: HeadingSize;
  id?: string;
  children: ReactNode;
  className?: string;
  style?: CSSProperties;
}) {
  return (
    <Tag id={id} className={cx(styles.heading, styles[`heading_${size}`], className)} style={style}>
      {children}
    </Tag>
  );
}

export function Eyebrow({ children }: { children: ReactNode }) {
  return <span className={styles.eyebrow}>{children}</span>;
}

type ButtonVariant = 'primary' | 'secondary' | 'ghost' | 'link';
type ButtonSize = 'sm' | 'md' | 'lg';

export function ButtonLink({
  href,
  children,
  variant = 'primary',
  size = 'md',
  icon,
  className,
  onClick,
  type,
  ariaLabel,
}: {
  href?: string;
  children: ReactNode;
  variant?: ButtonVariant;
  size?: ButtonSize;
  icon?: IconName;
  className?: string;
  onClick?: () => void;
  type?: 'button' | 'submit';
  ariaLabel?: string;
}) {
  const classes = cx(styles.button, styles[`button_${variant}`], styles[`button_${size}`], className);
  const content = (
    <>
      <span className={styles.buttonLabel}>{children}</span>
      {icon ? <Icon name={icon} size="md" className={styles.buttonIcon} /> : null}
    </>
  );

  if (!href) {
    return (
      <button type={type ?? 'button'} className={classes} onClick={onClick} aria-label={ariaLabel}>
        {content}
      </button>
    );
  }

  return (
    <a href={href} className={classes} onClick={onClick} aria-label={ariaLabel}>
      {content}
    </a>
  );
}

export function IconBadge({ name, tone = 'primary' }: { name: IconName; tone?: 'primary' | 'blue' | 'purple' | 'green' | 'amber' }) {
  return (
    <span className={cx(styles.iconBadge, styles[`iconBadge_${tone}`])}>
      <Icon name={name} size="lg" />
    </span>
  );
}

export function Marquee({
  children,
  duration = 38,
  gap = 40,
  className,
}: {
  children: ReactNode;
  duration?: number;
  gap?: number;
  className?: string;
}) {
  return (
    <div className={cx(styles.marquee, className)} aria-hidden="true">
      <div className={styles.marqueeTrack} style={{ animationDuration: `${duration}s`, ['--vyz-gap' as string]: `${gap}px` } as CSSProperties}>
        <div className={styles.marqueeGroup} style={{ gap, paddingRight: gap }}>
          {children}
        </div>
        <div className={styles.marqueeGroup} style={{ gap, paddingRight: gap }}>
          {children}
        </div>
      </div>
    </div>
  );
}

export function Sparkle({ size = 18 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden="true">
      <path d="M12 3l1.9 5.1L19 10l-5.1 1.9L12 17l-1.9-5.1L5 10l5.1-1.9L12 3z" fill="currentColor" />
      <path d="M19 15l.9 2.1L22 18l-2.1.9L19 21l-.9-2.1L16 18l2.1-.9L19 15z" fill="currentColor" opacity=".7" />
    </svg>
  );
}

export function DeviceFrame({
  src,
  alt,
  className,
  size = 'default',
}: {
  src?: string;
  alt: string;
  className?: string;
  size?: 'default' | 'large' | 'compact';
}) {
  return (
    <div className={cx(styles.device, styles[`device_${size}`], className)}>
      <div className={styles.deviceScreen}>
        {src ? (
          <img src={src} alt={alt} loading="lazy" decoding="async" className={styles.deviceShot} />
        ) : (
          <div className={cx(styles.devicePlaceholder, size === 'compact' && styles.devicePlaceholderCompact)}>
            <img src="/brand/vyzorix_icon_on_dark.svg" alt="" width={30} height={30} />
            <span>Screenshot coming soon</span>
          </div>
        )}
        <span className={styles.deviceGlare} aria-hidden="true" />
        <span className={styles.deviceCamera} aria-hidden="true" />
      </div>
    </div>
  );
}

const styles = {
  container: css({
    width: '100%',
    maxWidth: T.maxWidth,
    margin: '0 auto',
    padding: '0 24px',
    '@media (max-width: 640px)': { padding: '0 16px' },
  }),
  section: css({ padding: '64px 0', '@media (max-width: 768px)': { padding: '48px 0' } }),
  sectionCanvas: css({ background: T.color.canvas }),
  sectionSoft: css({ background: T.color.gray50 }),

  reveal: css({
    opacity: 0,
    transform: 'translateY(18px)',
    transition: 'opacity .65s cubic-bezier(.22,.61,.36,1), transform .65s cubic-bezier(.22,.61,.36,1)',
    [reduceMotion]: { opacity: 1, transform: 'none', transition: 'none' },
  }),
  revealVisible: css({ opacity: 1, transform: 'none' }),

  heading: css({
    margin: 0,
    fontFamily: T.fontHeading,
    fontWeight: 600,
    color: T.color.black,
    letterSpacing: '-0.025em',
    textWrap: 'balance',
  }),
  heading_display: css({
    fontSize: 'clamp(2.5rem, 5vw, 3.75rem)',
    lineHeight: 1.08,
    letterSpacing: '-0.035em',
  }),
  heading_xl: css({ fontSize: 'clamp(2rem, 3.6vw, 3rem)', lineHeight: 1.12 }),
  heading_lg: css({ fontSize: 'clamp(1.6rem, 2.6vw, 2.25rem)', lineHeight: 1.2 }),
  heading_md: css({ fontSize: 'clamp(1.25rem, 1.8vw, 1.5rem)', lineHeight: 1.3 }),
  heading_sm: css({ fontSize: '1.125rem', lineHeight: 1.4 }),

  eyebrow: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: 8,
    fontFamily: T.fontSans,
    fontSize: 12,
    fontWeight: 600,
    letterSpacing: '0.12em',
    textTransform: 'uppercase',
    color: T.color.primary,
  }),

  button: css({
    position: 'relative',
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 8,
    borderRadius: T.radius.md,
    fontFamily: T.fontSans,
    fontWeight: 600,
    textDecoration: 'none',
    whiteSpace: 'nowrap',
    cursor: 'pointer',
    transition: 'background-color .2s, border-color .2s, color .2s, box-shadow .2s, transform .2s',
    '&:focus-visible': { outline: `2px solid ${T.color.primary}`, outlineOffset: 2 },
    '&:active': { transform: 'translateY(1px)' },
    [reduceMotion]: { transition: 'none', transform: 'none' },
  }),
  button_primary: css({
    background: T.color.primary,
    color: T.color.white,
    border: `1px solid ${T.color.primaryHover}`,
    boxShadow: '0 1px 2px rgba(16,24,40,.06)',
    '&:hover': { background: T.color.primaryHover, boxShadow: '0 6px 18px rgba(139,30,63,.26)' },
  }),
  button_secondary: css({
    background: T.color.gray100,
    color: T.color.gray900,
    border: `1px solid ${T.color.gray100}`,
    '&:hover': { background: T.color.gray200, borderColor: T.color.gray200 },
  }),
  button_ghost: css({
    background: 'transparent',
    color: T.color.gray700,
    border: '1px solid transparent',
    '&:hover': { background: T.color.gray100, color: T.color.black },
  }),
  button_link: css({
    background: 'transparent',
    color: T.color.link,
    border: '1px solid transparent',
    paddingLeft: 0,
    paddingRight: 0,
    '&:hover': { color: T.color.linkHover },
    '&::after': {
      content: '""',
      position: 'absolute',
      left: 0,
      bottom: 6,
      height: 1,
      width: 0,
      background: 'currentColor',
      transition: 'width .2s',
    },
    '&:hover::after': { width: '100%' },
    '&:hover svg': { transform: 'translateX(3px)' },
    '& svg': { transition: 'transform .2s' },
  }),
  button_sm: css({ height: 36, padding: '0 14px', fontSize: 13 }),
  button_md: css({ height: 42, padding: '0 18px', fontSize: 14 }),
  button_lg: css({ height: 48, padding: '0 22px', fontSize: 16 }),
  buttonLabel: css({ display: 'inline-block' }),
  buttonIcon: css({ color: 'inherit', flexShrink: 0 }),

  iconBadge: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 44,
    height: 44,
    borderRadius: T.radius.lg,
    flexShrink: 0,
  }),
  iconBadge_primary: css({ background: T.color.primarySoft, color: T.color.primary }),
  iconBadge_blue: css({ background: T.color.blue100, color: T.color.blue600 }),
  iconBadge_purple: css({ background: T.color.purple100, color: '#9d1ab1' }),
  iconBadge_green: css({ background: T.color.green100, color: '#097347' }),
  iconBadge_amber: css({ background: '#fff4d6', color: '#af450a' }),

  marquee: css({ overflow: 'hidden', width: '100%' }),
  marqueeTrack: css({
    display: 'flex',
    width: 'max-content',
    animationName: marqueeHalf,
    animationTimingFunction: 'linear',
    animationIterationCount: 'infinite',
    [reduceMotion]: { animation: 'none' },
  }),
  marqueeGroup: css({ display: 'flex', alignItems: 'center', flexShrink: 0 }),

  device: css({
    '--vyz-screen-max': '560px',
    display: 'inline-flex',
    width: 'fit-content',
    maxWidth: '100%',
    padding: 10,
    background: '#0b0b0c',
    border: '1px solid rgba(255,255,255,.10)',
    borderRadius: 34,
    boxShadow: '0 30px 80px rgba(16,24,40,.28)',
  }),
  device_large: css({
    '--vyz-screen-max': '660px',
    padding: 12,
    borderRadius: 38,
    boxShadow: '0 36px 100px rgba(16,24,40,.32)',
  }),
  device_default: css({}),
  device_compact: css({
    '--vyz-screen-max': '190px',
    padding: 6,
    borderRadius: 20,
    boxShadow: '0 12px 30px rgba(16,24,40,.18)',
    '& > div': { borderRadius: 15 },
    '& > div > span:last-child': { width: 26, height: 3, top: 4 },
  }),
  deviceScreen: css({
    position: 'relative',
    display: 'flex',
    overflow: 'hidden',
    maxWidth: '100%',
    borderRadius: 26,
    background: '#000',
  }),
  deviceShot: css({
    display: 'block',
    width: 'auto',
    height: 'auto',
    maxWidth: '100%',
    maxHeight: 'var(--vyz-screen-max)',
    objectFit: 'contain',
  }),
  devicePlaceholder: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    justifyContent: 'center',
    gap: 10,
    width: 260,
    aspectRatio: '9 / 16',
    padding: 24,
    background: '#111214',
    color: 'rgba(230,230,230,.55)',
    fontSize: 12,
    textAlign: 'center',
  }),
  devicePlaceholderCompact: css({ width: 120, padding: 12, fontSize: 10, gap: 6 }),
  deviceGlare: css({
    position: 'absolute',
    inset: 0,
    pointerEvents: 'none',
    background: 'linear-gradient(135deg, rgba(255,255,255,.10) 0%, rgba(255,255,255,0) 34%)',
  }),
  deviceCamera: css({
    position: 'absolute',
    top: 7,
    left: '50%',
    width: 46,
    height: 5,
    transform: 'translateX(-50%)',
    borderRadius: 3,
    background: 'rgba(0,0,0,.72)',
    boxShadow: 'inset 0 0 0 1px rgba(255,255,255,.08)',
  }),
};

export const heroAnimation = fadeUp;
