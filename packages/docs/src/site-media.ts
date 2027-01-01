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

/**
 * "One Sentence", beside The Chair on /demo. It is computer generated throughout, with
 * simulated screens, and in English for both website languages.
 */
export const PROMO_FILM: SiteVideo = {
  id: "promo-film",
  language: "en",
  video: "remotearc-promo-6b32e712f35d.mp4",
  sha256: "6b32e712f35dbcafbbcee3197b0a5f5983869777b97f43469462c853a224bd47",
  poster: "remotearc-promo-poster-c4f5cbf922ca.webp",
  posterSha256: "c4f5cbf922caafd9a264b1f39f194c39e6515f4349e7cd73e9b3ca9ca61660b7",
  width: 1920,
  height: 1080,
  pictureHeight: 816,
  duration: 45.4,
};

/**
 * Two short story films, side by side on /use-cases/video-creation (its list is FILMS in
 * own-films.tsx). The one with the dominoes opens /demo and closes /about, and no page gives it a
 * name: its files and the code still have its first one, The Last Domino. "The Chair" is further
 * down on /demo. The first is computer generated throughout. So are the room and the chair in "The
 * Chair", where the hands on the phone, the hammock and the sunset are licensed stock footage and
 * the voice is synthetic. Every screen is simulated. One edition per language, with the subtitles
 * in the picture.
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

/**
 * Three product films that close /demo: "The Laptop", "Employee of the Month" and "One Thumb".
 * They are computer generated throughout, with simulated screens and, in the first and the
 * last, synthetic voices, and in English for both website languages.
 */
export const PRODUCT_FILMS: SiteVideo[] = [
  {
    id: "the-laptop-film",
    language: "en",
    video: "remotearc-the-laptop-0ecceca5bffc.mp4",
    sha256: "0ecceca5bffc161ac06bf12f53dd71d87117d857c662e8586f46f0cbf65e537c",
    poster: "remotearc-the-laptop-poster-e13ac4a45985.webp",
    posterSha256: "e13ac4a4598554e9c0dda846cd41202b716a865961e8044acca78f61c60d95b0",
    width: 1280,
    height: 720,
    pictureHeight: 544,
    duration: 39.8,
  },
  {
    id: "employee-of-the-month-film",
    language: "en",
    video: "remotearc-employee-of-the-month-0ba4807b4462.mp4",
    sha256: "0ba4807b4462637abbfa2988f3ab0e0be14ebb3573c5e019c2fd1a1bf0e42f24",
    poster: "remotearc-employee-of-the-month-poster-941ba656e97e.webp",
    posterSha256: "941ba656e97e0f251b9c1ab175b70d85909d761c75e6d4082b22c0f040852a32",
    width: 1280,
    height: 720,
    pictureHeight: 544,
    duration: 26.4,
  },
  {
    id: "one-thumb-film",
    language: "en",
    video: "remotearc-one-thumb-485bb1b1288c.mp4",
    sha256: "485bb1b1288cd732ce822f4327e2fd70ce51225048458d593c2694e057ba2116",
    poster: "remotearc-one-thumb-poster-74cb53606355.webp",
    posterSha256: "74cb53606355d64928f3740e01db9898f57dfefbcb5a21285089860900e2f557",
    width: 1280,
    height: 720,
    pictureHeight: 544,
    duration: 34.7,
  },
];

export const SITE_VIDEOS: SiteVideo[] = [
  PROMO_FILM,
  ...CHAIR_FILMS,
  ...LAST_DOMINO_FILMS,
  ...PRODUCT_FILMS,
];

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
