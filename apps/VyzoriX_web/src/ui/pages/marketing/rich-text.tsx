import { Fragment } from 'react';
import { css, cx } from '@emotion/css';
import { useStyles2, type VyzorixTheme } from '@vyzorix/ui';

const TOKEN = /(https?:\/\/[^\s]+|#[\p{L}\p{N}_]+|@[\p{L}\p{N}_.]+)/gu;

export function RichText({ text, className }: { text: string; className?: string }) {
  const styles = useStyles2(getStyles);
  const parts = text.split(TOKEN).filter((part) => part !== '');

  return (
    <p className={cx(styles.body, className)}>
      {parts.map((part, index) => {
        if (/^https?:\/\//.test(part)) {
          return (
            <a key={index} href={part} target="_blank" rel="noreferrer" className={styles.link}>
              {part}
            </a>
          );
        }
        if (/^#/.test(part)) {
          return (
            <a
              key={index}
              href={`https://www.facebook.com/hashtag/${encodeURIComponent(part.slice(1))}`}
              target="_blank"
              rel="noreferrer"
              className={styles.hashtag}
            >
              {part}
            </a>
          );
        }
        if (/^@/.test(part)) {
          return (
            <span key={index} className={styles.mention}>
              {part}
            </span>
          );
        }

        return <Fragment key={index}>{part}</Fragment>;
      })}
    </p>
  );
}

const getStyles = (theme: VyzorixTheme) => ({
  body: css({
    margin: 0,
    whiteSpace: 'pre-wrap',
    color: theme.colors.text.primary,
    lineHeight: 1.55,
    overflowWrap: 'anywhere',
  }),
  link: css({
    color: theme.colors.text.link,
    textDecoration: 'underline',
    textUnderlineOffset: 2,
  }),
  hashtag: css({
    color: theme.colors.primary.text,
    fontWeight: theme.typography.fontWeightMedium,
    textDecoration: 'none',
    '&:hover': { textDecoration: 'underline' },
  }),
  mention: css({
    color: theme.colors.primary.text,
    fontWeight: theme.typography.fontWeightMedium,
  }),
});
