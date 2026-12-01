import { getRequestConfig } from "next-intl/server";
import { publicEnv } from "./env";

export const locales = publicEnv.supportedLocales;
export const defaultLocale = publicEnv.defaultLocale;

export const localeDirection: Record<string, "ltr" | "rtl"> = {
  en: "ltr",
  ar: "rtl",
};

export function isRTL(locale: string) {
  return localeDirection[locale] === "rtl";
}

// Without-i18n-routing setup: no locale middleware runs, so resolve the
// locale via the awaitable requestLocale (next-intl >= 3.22) and fall back
// to the default. The legacy `locale` param never resolves here and made
// getLocale() 404 every page.
export default getRequestConfig(async ({ requestLocale }) => {
  const requested = await requestLocale;
  const effective =
    requested && locales.includes(requested) ? requested : defaultLocale;
  return {
    locale: effective,
    messages: (await import(`../../messages/${effective}.json`)).default,
    timeZone: "UTC",
  };
});
