#include <u.h>
#include <libc.h>
#include <bio.h>

void
main(void)
{
	char buf[32];
	Biobuf *b;

	b = Bfdopen(1, OWRITE);
	if(b == nil)
		sysfatal("Bfdopen: %r");
	seprint(buf, buf+sizeof buf, "native %d\n", 1);
	print("%s", buf);
	fprint(2, "stderr is fine\n");
	if(Bprint(b, "%s", "bio\n") < 0)
		perror("Bprint");
	if(Bterm(b) < 0)
		sysfatal("Bterm: %r");
	exits(0);
}
