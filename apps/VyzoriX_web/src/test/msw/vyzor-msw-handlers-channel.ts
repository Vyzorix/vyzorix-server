import { HttpResponse, http } from 'msw';

export function createChannelHandlers() {
  return [
    http.post(/\/crypto\/channel$/, () => new HttpResponse(null, { status: 404 })),
    http.get(/\/crypto\/channel\/key$/, () => new HttpResponse(null, { status: 404 })),
  ];
}
