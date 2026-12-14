import { useEffect, useRef, useState } from 'react';
import { Button, Card, Input, TextArea, useStyles2 } from '@vyzorix/ui';
import { describeError } from '@/lib/error';
import { notifyError, notifySuccess } from '@/stores/toast-store';
import {
  useCreateFacebookPost,
  usePublishFacebookPostNow,
  useUpdateFacebookPost,
  useUploadFacebookMedia,
  type MarketingPost,
} from '@/hooks/marketing/use-marketing';
import { fromLocalInput, toLocalInput } from './format';
import { marketingStyles } from './styles';

interface ComposerState {
  body: string;
  link: string;
  image: string;
  when: string;
  mediaId: string;
  mediaName: string;
}

const EMPTY_COMPOSER: ComposerState = { body: '', link: '', image: '', when: '', mediaId: '', mediaName: '' };

export function Composer({ editing, onDone }: { editing: MarketingPost | null; onDone: () => void }) {
  const styles = useStyles2(marketingStyles);
  const create = useCreateFacebookPost();
  const update = useUpdateFacebookPost();
  const publish = usePublishFacebookPostNow();
  const upload = useUploadFacebookMedia();
  const fileRef = useRef<HTMLInputElement>(null);
  const [state, setState] = useState<ComposerState>(EMPTY_COMPOSER);
  const [saving, setSaving] = useState(false);
  const [preview, setPreview] = useState('');
  const published = editing?.status === 'posted';

  useEffect(() => {
    if (editing) {
      setState({
        body: editing.body ?? '',
        link: editing.link_url ?? '',
        image: editing.image_url ?? '',
        when: toLocalInput(editing.scheduled_at),
        mediaId: editing.media_id ?? '',
        mediaName: editing.media_id ? 'Image attached' : '',
      });
    } else {
      setState(EMPTY_COMPOSER);
    }
    setPreview('');
  }, [editing]);

  const scheduledAt = fromLocalInput(state.when);
  const pending = saving || create.isPending || update.isPending || publish.isPending || upload.isPending;
  const tooLong = state.body.trim().length > 5000;

  const onFile = (event: React.ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0];
    event.target.value = '';
    if (!file) return;
    if (!file.type.startsWith('image/')) {
      notifyError('Only images can be attached');
      return;
    }
    setSaving(true);
    void (async () => {
      try {
        const result = await upload.mutateAsync({ data: { file } });
        setState((current) => ({ ...current, mediaId: result.media_id ?? '', mediaName: file.name }));
        setPreview(URL.createObjectURL(file));
        notifySuccess('Image uploaded', file.name);
      } catch (error) {
        notifyError('Could not upload the image', describeError(error));
      } finally {
        setSaving(false);
      }
    })();
  };

  const clearMedia = () => {
    setState((current) => ({ ...current, mediaId: '', mediaName: '' }));
    setPreview('');
  };

  const persist = async (mode: 'draft' | 'schedule') => {
    const body = state.body.trim();
    if (editing?.id) {
      const data = published
        ? { body }
        : {
            body,
            link_url: state.link.trim() || undefined,
            image_url: state.image.trim() || undefined,
            media_id: state.mediaId || undefined,
            scheduled_at: mode === 'schedule' ? scheduledAt : undefined,
          };

      return update.mutateAsync({ id: editing.id, data });
    }

    return create.mutateAsync({
      data: {
        body,
        link_url: state.link.trim() || undefined,
        image_url: state.image.trim() || undefined,
        media_id: state.mediaId || undefined,
        scheduled_at: mode === 'schedule' ? scheduledAt : undefined,
      },
    });
  };

  const run = (mode: 'draft' | 'schedule' | 'now') => {
    void (async () => {
      setSaving(true);
      try {
        if (published) {
          await persist('draft');
          notifySuccess('Post updated on Facebook');
        } else if (mode === 'now') {
          const post = editing ?? (await persist('draft'));
          if (!post.id) throw new Error('the post was not created');
          await publish.mutateAsync({ id: post.id });
          notifySuccess('Published to Facebook');
        } else {
          await persist(mode);
          notifySuccess(mode === 'schedule' ? 'Post scheduled' : 'Draft saved');
        }
        setState(EMPTY_COMPOSER);
        setPreview('');
        onDone();
      } catch (error) {
        notifyError('Could not save the post', describeError(error));
      } finally {
        setSaving(false);
      }
    })();
  };

  return (
    <Card heading={editing ? (published ? 'Edit published post' : 'Edit post') : 'New post'}>
      <div className={styles.form}>
        <label className={styles.field}>
          <span>Message</span>
          <TextArea
            value={state.body}
            onChange={(event) => setState({ ...state, body: event.target.value })}
            placeholder="What should the Page say?"
            rows={6}
            invalid={tooLong}
          />
          <span className={styles.counter}>{state.body.trim().length}/5000</span>
        </label>

        {published ? (
          <p className={styles.hint}>
            Published posts can only change their message. The link, image and schedule are fixed.
            The edit is applied to Facebook when you save.
          </p>
        ) : (
          <>
            <label className={styles.field}>
              <span>Link (optional)</span>
              <Input
                value={state.link}
                onChange={(event) => setState({ ...state, link: event.target.value })}
                placeholder="https://vyzorix.com"
                inputMode="url"
              />
            </label>
            <label className={styles.field}>
              <span>Image URL (optional)</span>
              <Input
                value={state.image}
                onChange={(event) => setState({ ...state, image: event.target.value })}
                placeholder="https://…/poster.png"
                inputMode="url"
              />
            </label>
            <div className={styles.mediaRow}>
              <input ref={fileRef} type="file" accept="image/*" hidden onChange={onFile} />
              <Button
                variant="secondary"
                size="sm"
                icon="upload"
                loading={upload.isPending}
                onClick={() => fileRef.current?.click()}
              >
                Attach image
              </Button>
              {state.mediaId ? (
                <span className={styles.mediaName}>
                  {state.mediaName || 'Image attached'}
                  <button type="button" className={styles.mediaRemove} onClick={clearMedia}>
                    Remove
                  </button>
                </span>
              ) : (
                <span className={styles.mediaHint}>Uploads as an unpublished photo (max 15 MB).</span>
              )}
            </div>
            {preview ? <img className={styles.preview} src={preview} alt="" /> : null}
            <label className={styles.field}>
              <span>Schedule (optional)</span>
              <Input
                type="datetime-local"
                value={state.when}
                onChange={(event) => setState({ ...state, when: event.target.value })}
              />
            </label>
          </>
        )}

        <div className={styles.formActions}>
          {published ? (
            <Button
              variant="primary"
              size="sm"
              loading={pending}
              disabled={!state.body.trim() || tooLong}
              onClick={() => run('draft')}
            >
              Save changes
            </Button>
          ) : (
            <>
              <Button
                variant="secondary"
                size="sm"
                loading={pending}
                disabled={!state.body.trim() || tooLong}
                onClick={() => run('draft')}
              >
                Save draft
              </Button>
              <Button
                variant="secondary"
                size="sm"
                loading={pending}
                disabled={!state.body.trim() || tooLong || !scheduledAt}
                onClick={() => run('schedule')}
              >
                Schedule
              </Button>
              <Button
                variant="primary"
                size="sm"
                loading={pending}
                disabled={!state.body.trim() || tooLong}
                onClick={() => run('now')}
              >
                Publish now
              </Button>
            </>
          )}
          {editing ? (
            <Button variant="secondary" size="sm" onClick={onDone}>
              Cancel
            </Button>
          ) : null}
        </div>
      </div>
    </Card>
  );
}
