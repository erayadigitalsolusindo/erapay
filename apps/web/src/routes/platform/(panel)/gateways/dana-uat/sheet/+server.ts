import { guardPlatform } from '../../../../../../lib/server/platform';
// Template asli dari DANA, dibundel di server (bukan static/), jadi hanya bisa diunduh setelah login DEWA.
import sheet from '../../../../../../lib/server/dana/skenario-qris-mpm.xlsx?inline';
import type { RequestHandler } from './$types';

export const GET: RequestHandler = ({ locals, cookies }) => {
	guardPlatform(locals, cookies);
	const body = Buffer.from(sheet.slice(sheet.indexOf(',') + 1), 'base64');
	return new Response(body, {
		headers: {
			'content-type': 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet',
			'content-disposition': 'attachment; filename="Skenario Functional Test - QRIS MPM (New).xlsx"',
			'cache-control': 'private, no-store'
		}
	});
};
