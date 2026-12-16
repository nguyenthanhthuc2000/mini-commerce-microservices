const money = new Intl.NumberFormat('vi-VN', { style: 'currency', currency: 'VND' });
const dateTime = new Intl.DateTimeFormat('vi-VN', { dateStyle: 'short', timeStyle: 'short' });

export const formatMoney = (amount: number): string => money.format(amount);
export const formatDateTime = (iso: string): string => dateTime.format(new Date(iso));
