export const displayDate = (value: string, short = false) =>
  new Intl.DateTimeFormat('id-ID', {
    dateStyle: 'medium',
    ...(short ? {} : { timeStyle: 'short' as const }),
  }).format(new Date(value));
