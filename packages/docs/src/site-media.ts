/**
 * Website videos served from the site's media storage through the same
 * approved /media/demo-gallery/ route as the use-case gallery. Filenames carry the first
 * 12 hex characters of their SHA-256; bytes stay outside Git.
 */
export type SiteVideo = {
  id: string;
  language: "en" | "zh";
  video: string;
  sha256: string;
  poster: string;
  posterSha256: string;
  width: number;
  height: number;
  /** The picture's own height, for a film with black bars above and below: its cover is shown
   * without them. They stay while it plays, because the subtitles stand in them. */
  pictureHeight?: number;
  duration: number;
};

/** How much larger to show a film's cover for its picture to fill the whole frame. */
export const coverScale = ({ height, pictureHeight = height }: SiteVideo) => height / pictureHeight;

/** The homepage product film, one edition per website language. */
export const PRODUCT_FILMS: SiteVideo[] = [
  {
    id: "product-film-en",
    language: "en",
    video: "remote-arc-film-en-04f2250f970d.mp4",
    sha256: "04f2250f970dee6e72811c107cfd91dea8dcd0e16899d70c6a8bec026cb36271",
    poster: "remote-arc-film-en-poster-8b2acd940d89.webp",
    posterSha256: "8b2acd940d891c00cf3821b8c9a81544776d1c4bde0408cc68c14291d53a37e4",
    width: 1920,
    height: 1080,
    duration: 55.8,
  },
  {
    id: "product-film-zh",
    language: "zh",
    video: "remote-arc-film-zh-95b6aad80905.mp4",
    sha256: "95b6aad8090543005bb81f3d4779cbb7c688f6c53364b4ea60fefa8c933ae8ec",
    poster: "remote-arc-film-zh-poster-9ed4292de0e2.webp",
    posterSha256: "9ed4292de0e2e443fb3ccd0d29e78f742f3605d5ad32b1bb65d08489ff850cf9",
    width: 1920,
    height: 1080,
    duration: 55.8,
  },
];

/**
 * The 46-second promo film (live-action footage, CG data centre and site UI captures),
 * pinned above the product film on /demo and shown on /about. One edition per language.
 */
export const PROMO_FILMS: SiteVideo[] = [
  {
    id: "promo-film-en",
    language: "en",
    video: "remote-arc-promo-en-f500ba4a2c1f.mp4",
    sha256: "f500ba4a2c1fc0541933d041a298fead069d8846894c646468f7b1402cffc83e",
    poster: "remote-arc-promo-en-poster-e35d27296354.webp",
    posterSha256: "e35d272963543f10625e2622edd1fc2850b869a4e2ea1082ec3c81894dfd2d0e",
    width: 1920,
    height: 1080,
    duration: 46.0,
  },
  {
    id: "promo-film-zh",
    language: "zh",
    video: "remote-arc-promo-zh-c228174ec7f9.mp4",
    sha256: "c228174ec7f955209147b2fdf063f86134838d07cec5b662dd31fdca25d91b02",
    poster: "remote-arc-promo-zh-poster-6a2b4d3d1782.webp",
    posterSha256: "6a2b4d3d178292734f9a2a95526321a26686c3002e72d76a137ea0f52cb86e9b",
    width: 1920,
    height: 1080,
    duration: 46.0,
  },
];

/**
 * Two short story films, shown side by side on /demo and on /use-cases/video-creation (its
 * list is FILMS in own-films.tsx). "The Last Domino" is computer generated
 * throughout. So are the room and the chair in "The Chair", where the hands on the phone, the
 * hammock and the sunset are licensed stock footage and the voice is synthetic. Every screen
 * is simulated. One edition per language, with the subtitles in the picture.
 */
export const CHAIR_FILMS: SiteVideo[] = [
  {
    id: "chair-film-en",
    language: "en",
    video: "remotearc-the-chair-en-65998895efa1.mp4",
    sha256: "65998895efa156e4bbb256f90844eaecbe91d5e8762ed42b5ea2a3d7c0ee9967",
    poster: "remotearc-the-chair-en-poster-b7203fec18e2.webp",
    posterSha256: "b7203fec18e2a7b0c1e9af0445eaeee0bd3e56c55c714e205d04ae929f49707f",
    width: 1920,
    height: 1080,
    pictureHeight: 816,
    duration: 61.6,
  },
  {
    id: "chair-film-zh",
    language: "zh",
    video: "remotearc-the-chair-zh-03f03b956b31.mp4",
    sha256: "03f03b956b31e05d71adf72c985ef4ff523c98b4b55e67e37e089d15a881295a",
    poster: "remotearc-the-chair-zh-poster-7b08c1c14ea0.webp",
    posterSha256: "7b08c1c14ea0bc61dcffb6aecfa3daa0d929012408bb6d463a0e970ae732e55f",
    width: 1920,
    height: 1080,
    pictureHeight: 816,
    duration: 68.5,
  },
];

export const LAST_DOMINO_FILMS: SiteVideo[] = [
  {
    id: "last-domino-film-en",
    language: "en",
    video: "remotearc-last-domino-en-2aea3ba0158f.mp4",
    sha256: "2aea3ba0158f71a38fe1b6eed586571036158924a62812aeb8af61a75fe98b6a",
    poster: "remotearc-last-domino-en-poster-0e8107de99cd.webp",
    posterSha256: "0e8107de99cd7d21125ed4a18959303c151663e89e76cc101ce656a453051a0f",
    width: 1920,
    height: 1080,
    pictureHeight: 816,
    duration: 50.5,
  },
  {
    id: "last-domino-film-zh",
    language: "zh",
    video: "remotearc-last-domino-zh-c2f144d9063e.mp4",
    sha256: "c2f144d9063eb61e1952f03f897c3820f08e27c1105291a3e727a47703b849ed",
    poster: "remotearc-last-domino-zh-poster-0e8107de99cd.webp",
    posterSha256: "0e8107de99cd7d21125ed4a18959303c151663e89e76cc101ce656a453051a0f",
    width: 1920,
    height: 1080,
    pictureHeight: 816,
    duration: 50.5,
  },
];

export const SITE_VIDEOS: SiteVideo[] = [
  ...PROMO_FILMS,
  ...CHAIR_FILMS,
  ...LAST_DOMINO_FILMS,
  ...PRODUCT_FILMS,
];

export const productFilm = (language: string) =>
  PRODUCT_FILMS.find((film) => film.language === language) ?? PRODUCT_FILMS[0]!;

export const promoFilm = (language: string) =>
  PROMO_FILMS.find((film) => film.language === language) ?? PROMO_FILMS[0]!;

export const chairFilm = (language: string) =>
  CHAIR_FILMS.find((film) => film.language === language) ?? CHAIR_FILMS[0]!;

export const lastDominoFilm = (language: string) =>
  LAST_DOMINO_FILMS.find((film) => film.language === language) ?? LAST_DOMINO_FILMS[0]!;

/**
 * Films on YouTube, embedded from youtube-nocookie.com only after the viewer presses
 * play; until then the page shows our own poster from the site's /films/. Both are
 * the English editions: computer use operating a demo invoicing app through the Agent's
 * own desktop input, and the Agent Orchestration Dashboard with scripted agents.
 */
export type YouTubeFilm = {
  id: string;
  youtubeId: string;
  /**
   * The title exactly as YouTube shows it, which the regression check compares.
   * The videos were published as "Remote Arc", so this keeps the two words until
   * they are renamed on YouTube; the site shows its own localized label instead.
   */
  title: string;
  poster: string;
  duration: number;
};

export const COMPUTER_USE_FILM: YouTubeFilm = {
  id: "computer-use-film",
  youtubeId: "qRRHeOuFg_U",
  title: "Let your AI use the apps that have no API | Remote Arc Computer Use",
  poster: "/films/computer-use.webp",
  duration: 30.0,
};

export const ORCHESTRATION_FILM: YouTubeFilm = {
  id: "orchestration-film",
  youtubeId: "ltoBWMI-lJc",
  title: "Claude Code, Codex and Gemini CLI, side by side | Remote Arc Agent Orchestration",
  poster: "/films/coding-agents.webp",
  duration: 53.7,
};

export const YOUTUBE_FILMS: YouTubeFilm[] = [COMPUTER_USE_FILM, ORCHESTRATION_FILM];
