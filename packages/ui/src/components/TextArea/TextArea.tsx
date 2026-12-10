import { cx } from '@emotion/css';
import { forwardRef, type TextareaHTMLAttributes } from 'react';
import { type VyzorixTheme } from '../../theme/types';
import { useStyles2 } from '../../theme/ThemeContext';
import { controlStyles } from '../_shared/inputStyles';
import { useFieldContext } from '../Field/FieldContext';
import { css } from '@emotion/css';

export interface TextAreaProps extends TextareaHTMLAttributes<HTMLTextAreaElement> {
  invalid?: boolean;
}

const getStyles = (theme: VyzorixTheme, invalid?: boolean) => ({
  control: css([controlStyles(theme, invalid), { resize: 'vertical', minHeight: theme.spacing(10) }]),
});

export const TextArea = forwardRef<HTMLTextAreaElement, TextAreaProps>(
  ({ invalid, className, id, 'aria-describedby': describedByProp, ...rest }, ref) => {
    const styles = useStyles2(getStyles, invalid);
    const field = useFieldContext();
    const controlId = id ?? field?.id;
    const describedBy = describedByProp ?? field?.['aria-describedby'];
    const isInvalid = invalid ?? field?.['aria-invalid'];

    return (
      <textarea
        ref={ref}
        id={controlId}
        aria-invalid={isInvalid || undefined}
        aria-describedby={describedBy}
        className={cx(styles.control, className)}
        {...rest}
      />
    );
  },
);

TextArea.displayName = 'TextArea';
