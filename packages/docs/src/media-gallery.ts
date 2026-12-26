/** Where the website serves a film, a poster or a gallery image from. The files are in the
 * site's media storage, outside Git; gallery-assets.ts lists the ones it may serve. */
export const mediaDemoPath = (file: string) => "/media/demo-gallery/" + file;
