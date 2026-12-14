import { useEffect } from 'react';
import { css, cx } from '@emotion/css';
import { Icon, useStyles2, type VyzorixTheme } from '@vyzorix/ui';

export function PhotoViewer({
  photos,
  index,
  onIndex,
  onClose,
}: {
  photos: string[];
  index: number;
  onIndex: (index: number) => void;
  onClose: () => void;
}) {
  const styles = useStyles2(getStyles);

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
      if (event.key === 'ArrowLeft') onIndex((index - 1 + photos.length) % photos.length);
      if (event.key === 'ArrowRight') onIndex((index + 1) % photos.length);
    };
    document.addEventListener('keydown', onKey);

    return () => document.removeEventListener('keydown', onKey);
  }, [index, photos.length, onIndex, onClose]);

  if (photos.length === 0) return null;

  return (
    <div
      className={styles.overlay}
      role="dialog"
      aria-modal="true"
      aria-label="Photo viewer"
      onClick={onClose}
    >
      <button type="button" className={styles.close} onClick={onClose} aria-label="Close">
        <Icon name="x" size="lg" />
      </button>
      {photos.length > 1 ? (
        <button
          type="button"
          className={cx(styles.nav, styles.prev)}
          aria-label="Previous photo"
          onClick={(event) => {
            event.stopPropagation();
            onIndex((index - 1 + photos.length) % photos.length);
          }}
        >
          <Icon name="chevron-left" size="xl" />
        </button>
      ) : null}
      <img
        className={styles.image}
        src={photos[index]}
        alt=""
        onClick={(event) => event.stopPropagation()}
      />
      {photos.length > 1 ? (
        <button
          type="button"
          className={cx(styles.nav, styles.next)}
          aria-label="Next photo"
          onClick={(event) => {
            event.stopPropagation();
            onIndex((index + 1) % photos.length);
          }}
        >
          <Icon name="chevron-right" size="xl" />
        </button>
      ) : null}
      {photos.length > 1 ? (
        <span className={styles.counter}>
          {index + 1} / {photos.length}
        </span>
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  overlay: css({
    position: 'fixed',
    inset: 0,
    zIndex: 1200,
    display: 'grid',
    placeItems: 'center',
    background: 'rgba(0,0,0,0.92)',
    padding: theme.spacing(4),
  }),
  image: css({
    maxWidth: '92vw',
    maxHeight: '88vh',
    objectFit: 'contain',
    borderRadius: theme.shape.radius.default,
    boxShadow: '0 20px 60px rgba(0,0,0,0.5)',
  }),
  close: css({
    position: 'fixed',
    top: theme.spacing(2),
    right: theme.spacing(2),
    display: 'grid',
    placeItems: 'center',
    width: 40,
    height: 40,
    border: 'none',
    borderRadius: '50%',
    background: 'rgba(255,255,255,0.12)',
    color: '#fff',
    cursor: 'pointer',
  }),
  nav: css({
    position: 'fixed',
    top: '50%',
    transform: 'translateY(-50%)',
    display: 'grid',
    placeItems: 'center',
    width: 44,
    height: 44,
    border: 'none',
    borderRadius: '50%',
    background: 'rgba(255,255,255,0.12)',
    color: '#fff',
    cursor: 'pointer',
  }),
  prev: css({ left: theme.spacing(2) }),
  next: css({ right: theme.spacing(2) }),
  counter: css({
    position: 'fixed',
    bottom: theme.spacing(2),
    left: '50%',
    transform: 'translateX(-50%)',
    color: '#fff',
    fontSize: theme.typography.sm.fontSize,
    fontVariantNumeric: 'tabular-nums',
  }),
});
