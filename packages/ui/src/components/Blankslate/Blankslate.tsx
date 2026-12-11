import { css, cx } from '@emotion/css';
import { createContext, forwardRef, useContext, useMemo, type ReactNode } from 'react';
import { type VyzorixTheme } from '../../theme/types';
import { useStyles2 } from '../../theme/ThemeContext';
import { Button } from '../Button';
import { Icon, type IconName } from '../Icon';
import { Link } from '../Link';

export type BlankslateSize = 'small' | 'medium' | 'large';

const BlankslateContext = createContext<{ size: BlankslateSize }>({ size: 'medium' });

export interface BlankslateProps extends React.HTMLAttributes<HTMLDivElement> {
  border?: boolean;
  narrow?: boolean;
  spacious?: boolean;
  size?: BlankslateSize;
}

const BlankslateRoot = forwardRef<HTMLDivElement, BlankslateProps>(function Blankslate(
  { border, narrow, spacious, size = 'medium', className, children, ...rest },
  ref,
) {
  const styles = useStyles2(getStyles, size);
  const value = useMemo(() => ({ size }), [size]);

  return (
    <BlankslateContext.Provider value={value}>
      <div
        ref={ref}
        data-component="Blankslate"
        data-size={size}
        className={cx(
          styles.root,
          border && styles.border,
          narrow && styles.narrow,
          spacious && styles.spacious,
          className,
        )}
        {...rest}
      >
        {children}
      </div>
    </BlankslateContext.Provider>
  );
});

export type BlankslateVisualProps = React.HTMLAttributes<HTMLSpanElement>;

function Visual({ children, className, ...rest }: BlankslateVisualProps) {
  const { size } = useContext(BlankslateContext);
  const styles = useStyles2(getStyles, size);
  return (
    <span data-component="Blankslate.Visual" className={cx(styles.visual, className)} {...rest}>
      {children}
    </span>
  );
}

export interface BlankslateHeadingProps extends React.HTMLAttributes<HTMLHeadingElement> {
  as?: 'h1' | 'h2' | 'h3' | 'h4' | 'h5' | 'h6';
}

function Heading({ as = 'h2', children, className, ...rest }: BlankslateHeadingProps) {
  const { size } = useContext(BlankslateContext);
  const styles = useStyles2(getStyles, size);
  const Component = as;

  return (
    <Component data-component="Blankslate.Heading" className={cx(styles.heading, className)} {...rest}>
      {children}
    </Component>
  );
}

export type BlankslateDescriptionProps = React.HTMLAttributes<HTMLParagraphElement>;

function Description({ children, className, ...rest }: BlankslateDescriptionProps) {
  const { size } = useContext(BlankslateContext);
  const styles = useStyles2(getStyles, size);
  return (
    <p data-component="Blankslate.Description" className={cx(styles.description, className)} {...rest}>
      {children}
    </p>
  );
}

export type BlankslateActionsProps = React.HTMLAttributes<HTMLDivElement>;

function Actions({ children, className, ...rest }: BlankslateActionsProps) {
  const { size } = useContext(BlankslateContext);
  const styles = useStyles2(getStyles, size);
  return (
    <div data-component="Blankslate.Actions" className={cx(styles.actions, className)} {...rest}>
      {children}
    </div>
  );
}

export interface BlankslatePrimaryActionProps {
  children: ReactNode;
  href?: string;
  icon?: IconName;
  onClick?: () => void;
  className?: string;
}

function PrimaryAction({ children, href, icon, onClick, className }: BlankslatePrimaryActionProps) {
  const { size } = useContext(BlankslateContext);
  const styles = useStyles2(getStyles, size);

  return (
    <div data-component="Blankslate.PrimaryAction" className={cx(styles.action, className)}>
      {href ? (
        <a className={styles.primaryLink} href={href}>
          {icon ? <Icon name={icon} size="sm" /> : null}
          {children}
        </a>
      ) : (
        <Button variant="primary" size={size === 'small' ? 'sm' : 'md'} icon={icon} onClick={onClick}>
          {children}
        </Button>
      )}
    </div>
  );
}

export interface BlankslateSecondaryActionProps {
  children: ReactNode;
  href: string;
  className?: string;
}

function SecondaryAction({ children, href, className }: BlankslateSecondaryActionProps) {
  const { size } = useContext(BlankslateContext);
  const styles = useStyles2(getStyles, size);
  return (
    <div data-component="Blankslate.SecondaryAction" className={cx(styles.action, className)}>
      <Link href={href}>{children}</Link>
    </div>
  );
}

export const Blankslate = Object.assign(BlankslateRoot, {
  Visual,
  Heading,
  Description,
  Actions,
  PrimaryAction,
  SecondaryAction,
});

const getStyles = (theme: VyzorixTheme, size: BlankslateSize = 'medium') => ({
  root: css({
    display: 'flex',
    flexDirection: 'column',
    alignItems: 'center',
    justifyContent: 'center',
    textAlign: 'center',
    gap: theme.spacing(1.5),
    padding:
      size === 'small' ? theme.spacing(3) : size === 'large' ? theme.spacing(6) : theme.spacing(5),
  }),
  border: css({
    border: `1px solid ${theme.colors.border.medium}`,
    borderRadius: theme.shape.radius.default,
  }),
  narrow: css({ maxWidth: 420, marginLeft: 'auto', marginRight: 'auto' }),
  spacious: css({ padding: `${theme.spacing(7)} ${theme.spacing(4)}` }),
  visual: css({
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    color: theme.colors.text.primary,
    marginBottom: theme.spacing(0.5),
  }),
  heading: css({
    margin: 0,
    fontSize:
      size === 'small'
        ? theme.typography.base.fontSize
        : size === 'large'
          ? theme.typography.xl.fontSize
          : theme.typography.lg.fontSize,
    fontWeight: theme.typography.fontWeightMedium,
    color: theme.colors.text.primary,
    letterSpacing: '-0.01em',
  }),
  description: css({
    margin: 0,
    maxWidth: 460,
    fontSize: theme.typography.sm.fontSize,
    lineHeight: 1.65,
    color: theme.colors.text.secondary,
  }),
  actions: css({
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'center',
    justifyContent: 'center',
    gap: theme.spacing(1),
    marginTop: theme.spacing(1),
  }),
  action: css({ display: 'inline-flex' }),
  primaryLink: css({
    display: 'inline-flex',
    alignItems: 'center',
    gap: theme.spacing(1),
    padding: size === 'small' ? '4px 8px' : '8px 16px',
    borderRadius: theme.shape.radius.default,
    background: theme.colors.primary.main,
    color: theme.colors.primary.contrastText,
    fontWeight: theme.typography.fontWeightMedium,
    textDecoration: 'none',
    '&:hover': { background: theme.colors.primary.mainEmphasis },
  }),
});
