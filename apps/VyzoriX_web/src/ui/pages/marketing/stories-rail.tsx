import { useEffect, useRef, useState } from 'react';
import { css, cx, keyframes } from '@emotion/css';
import { Icon, LoadingPlaceholder, useStyles2, type VyzorixTheme } from '@vyzorix/ui';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import {
  useCreateFacebookStory,
  useFacebookStories,
  useUploadFacebookMedia,
  type MarketingStory,
} from '@/hooks/marketing/use-marketing';
import { formatWhen } from './format';
import { PageAvatar } from './page-avatar';

const storyProgress = keyframes({
  from: { width: '0%' },
  to: { width: '100%' },
});

export function StoriesRail({
  profilePicture,
  pageName,
}: {
  profilePicture?: string;
  pageName: string;
}) {
  const styles = useStyles2(getStyles);
  const stories = useFacebookStories();
  const create = useCreateFacebookStory();
  const upload = useUploadFacebookMedia();
  const fileRef = useRef<HTMLInputElement>(null);
  const [viewing, setViewing] = useState<number | null>(null);
  const items = stories.data?.stories ?? [];
  const busy = upload.isPending || create.isPending;

  const onFile = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    if (!file.type.startsWith('image/')) {
      notifyError('Only images can be used for a story');

      return;
    }
    void (async () => {
      try {
        const media = await upload.mutateAsync({ data: { file } });
        if (!media.media_id) throw new Error('the image was not uploaded');
        await create.mutateAsync({ data: { media_id: media.media_id } });
        notifySuccess('Story published');
      } catch (error) {
        notifyError('Could not publish the story', describeError(error));
      }
    })();
  };

  return (
    <section className={styles.rail} aria-label="Stories">
      <input ref={fileRef} type="file" accept="image/*" hidden onChange={onFile} />
      <button
        type="button"
        className={styles.card}
        onClick={() => fileRef.current?.click()}
        disabled={busy}
      >
        <span className={styles.createAvatar}>
          <PageAvatar src={profilePicture} name={pageName} size={64} />
          <span className={styles.createPlus}>
            <Icon name="plus" size="sm" />
          </span>
        </span>
        <span className={styles.cardLabel}>{busy ? 'Publishing…' : 'Create story'}</span>
      </button>

      {items.map((story, index) => (
        <button key={story.id} type="button" className={styles.card} onClick={() => setViewing(index)}>
          <span className={styles.storyRing}>
            {story.media_url ? (
              <img className={styles.storyThumb} src={story.media_url} alt="" loading="lazy" />
            ) : (
              <PageAvatar src={profilePicture} name={pageName} size={64} />
            )}
          </span>
          <span className={styles.cardLabel}>{story.caption || 'Story'}</span>
        </button>
      ))}

      {stories.isLoading ? <LoadingPlaceholder text="Loading stories…" /> : null}

      {viewing !== null && items.length > 0 ? (
        <StoryViewer
          stories={items}
          index={viewing}
          pageName={pageName}
          profilePicture={profilePicture}
          onIndex={setViewing}
          onClose={() => setViewing(null)}
        />
      ) : null}
    </section>
  );
}

function StoryViewer({
  stories,
  index,
  pageName,
  profilePicture,
  onIndex,
  onClose,
}: {
  stories: MarketingStory[];
  index: number;
  pageName: string;
  profilePicture?: string;
  onIndex: (index: number) => void;
  onClose: () => void;
}) {
  const styles = useStyles2(getStyles);
  const story = stories[index];

  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') onClose();
      if (event.key === 'ArrowLeft') onIndex((index - 1 + stories.length) % stories.length);
      if (event.key === 'ArrowRight') onIndex((index + 1) % stories.length);
    };
    document.addEventListener('keydown', onKey);

    return () => document.removeEventListener('keydown', onKey);
  }, [index, stories.length, onIndex, onClose]);

  useEffect(() => {
    const timer = setTimeout(() => {
      if (index + 1 < stories.length) onIndex(index + 1);
      else onClose();
    }, 5000);

    return () => clearTimeout(timer);
  }, [index, stories.length, onIndex, onClose]);

  if (!story) return null;

  return (
    <div className={styles.viewer} role="dialog" aria-modal="true" aria-label="Story viewer">
      <div className={styles.progress}>
        {stories.map((_, position) => (
          <span key={position} className={styles.progressBar}>
            {position < index ? (
              <span className={styles.progressFill} style={{ width: '100%' }} />
            ) : position === index ? (
              <span
                className={styles.progressFill}
                style={{ animation: `${storyProgress} 5s linear forwards` }}
              />
            ) : null}
          </span>
        ))}
      </div>

      <header className={styles.head}>
        <PageAvatar src={profilePicture} name={pageName} size={36} />
        <span className={styles.headText}>
          <strong>{pageName}</strong>
          <span>{formatWhen(story.created_time)}</span>
        </span>
        <button type="button" className={styles.close} onClick={onClose} aria-label="Close story">
          <Icon name="x" size="lg" />
        </button>
      </header>

      {story.media_url ? (
        <img className={styles.image} src={story.media_url} alt="" />
      ) : null}
      {story.caption ? <p className={styles.caption}>{story.caption}</p> : null}

      {stories.length > 1 ? (
        <>
          <button
            type="button"
            className={cx(styles.nav, styles.prev)}
            aria-label="Previous story"
            onClick={() => onIndex((index - 1 + stories.length) % stories.length)}
          >
            <Icon name="chevron-left" size="xl" />
          </button>
          <button
            type="button"
            className={cx(styles.nav, styles.next)}
            aria-label="Next story"
            onClick={() => onIndex((index + 1) % stories.length)}
          >
            <Icon name="chevron-right" size="xl" />
          </button>
        </>
      ) : null}
    </div>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  rail: css({
    display: 'flex',
    alignItems: 'flex-start',
    gap: theme.spacing(1.5),
    padding: theme.spacing(1.5),
    overflowX: 'auto',
    borderRadius: theme.shape.radius.default,
    border: `1px solid ${theme.colors.border.weak}`,
    background: theme.colors.background.primary,
  }),
  card: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    gap: 6,
    minWidth: 82,
    maxWidth: 82,
    padding: 0,
    border: 'none',
    background: 'transparent',
    color: theme.colors.text.primary,
    cursor: 'pointer',
    '&:disabled': { cursor: 'progress', opacity: 0.7 },
  }),
  createAvatar: css({ position: 'relative', display: 'inline-flex' }),
  createPlus: css({
    position: 'absolute',
    right: -2,
    bottom: -2,
    display: 'grid',
    placeItems: 'center',
    width: 24,
    height: 24,
    borderRadius: '50%',
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    border: `2px solid ${theme.colors.background.primary}`,
  }),
  storyRing: css({
    display: 'inline-grid',
    placeItems: 'center',
    width: 70,
    height: 70,
    padding: 3,
    borderRadius: '50%',
    background: `linear-gradient(135deg, ${theme.colors.primary.main}, ${theme.colors.primary.mainEmphasis})`,
  }),
  storyThumb: css({
    width: 64,
    height: 64,
    borderRadius: '50%',
    objectFit: 'cover',
    border: `3px solid ${theme.colors.background.primary}`,
    background: theme.colors.background.secondary,
  }),
  cardLabel: css({
    maxWidth: 82,
    overflow: 'hidden',
    textOverflow: 'ellipsis',
    whiteSpace: 'nowrap',
    fontSize: theme.typography.sm.fontSize,
    color: theme.colors.text.secondary,
  }),
  viewer: css({
    position: 'fixed',
    inset: 0,
    zIndex: 1300,
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    justifyContent: 'center',
    gap: theme.spacing(1.5),
    padding: `${theme.spacing(6)} ${theme.spacing(3)}`,
    background: '#000',
  }),
  progress: css({
    position: 'fixed',
    top: theme.spacing(1.5),
    left: theme.spacing(1.5),
    right: theme.spacing(1.5),
    display: 'flex',
    gap: 4,
  }),
  progressBar: css({
    flex: 1,
    height: 3,
    borderRadius: 999,
    background: 'rgba(255,255,255,0.3)',
    overflow: 'hidden',
  }),
  progressFill: css({ display: 'block', height: '100%', background: '#fff' }),
  head: css({
    position: 'fixed',
    top: theme.spacing(3),
    left: theme.spacing(1.5),
    right: theme.spacing(1.5),
    display: 'flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    color: '#fff',
  }),
  headText: css({
    display: 'flex',
    flexDirection: 'column',
    gap: 1,
    '& strong': { fontSize: theme.typography.sm.fontSize },
    '& span': { fontSize: theme.typography.sm.fontSize, color: 'rgba(255,255,255,0.7)' },
  }),
  close: css({
    marginLeft: 'auto',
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
  image: css({ maxWidth: '92vw', maxHeight: '76vh', objectFit: 'contain', borderRadius: 8 }),
  caption: css({ margin: 0, maxWidth: 640, color: '#fff', textAlign: 'center', fontSize: theme.typography.base.fontSize }),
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
});
