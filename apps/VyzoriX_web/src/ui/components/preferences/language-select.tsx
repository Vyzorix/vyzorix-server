import { Combobox, type ComboboxOption } from '@vyzorix/ui';
import { VYZOR_AVAILABLE_LANGUAGES } from '@/lib/i18n';

export function languageOptions(includeDefault = false): ComboboxOption[] {
  const options: ComboboxOption[] = VYZOR_AVAILABLE_LANGUAGES.map((language) => ({
    value: language.value,
    label: language.label,
    description:
      language.englishLabel === language.label && language.direction === 'ltr'
        ? undefined
        : language.direction === 'rtl'
          ? `${language.englishLabel} · right-to-left`
          : language.englishLabel,
  }));

  return includeDefault
    ? [{ value: '', label: 'Default', description: 'Inherit the organisation default' }, ...options]
    : options;
}

export interface LanguageSelectProps {
  value: string;
  onChange: (value: string) => void;
  'aria-label'?: string;
  includeDefault?: boolean;
  disabled?: boolean;
}

export function LanguageSelect({
  value,
  onChange,
  'aria-label': ariaLabel,
  includeDefault = false,
  disabled,
}: LanguageSelectProps) {
  return (
    <Combobox
      options={languageOptions(includeDefault)}
      value={value}
      onChange={(next) => onChange(next ?? '')}
      aria-label={ariaLabel}
      disabled={disabled}
      searchable={includeDefault}
    />
  );
}
