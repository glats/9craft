#include <u.h>
#include <libc.h>

void
main(void)
{
	char buf[64];

	print("hello\n");
	fprint(2, "bad\n");
	snprint(buf, sizeof buf, "x");
	sysfatal("cannot write: %r");
	exits(0);
}
