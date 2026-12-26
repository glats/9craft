#include <u.h>
#include <libc.h>

int
same(char *a, char *b, char *c, int n)
{
	if(strcmp(a, b) == 0)
		return 1;
	if(strcmp(a, c) != 0 && n > 0)
		return 2;
	if(memcmp(a, b, n) != 0)
		return 3;
	while(strcmp(a, b) == 0)
		return 4;
	return 0;
}
