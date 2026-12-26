#include <u.h>
#include <libc.h>

char *
find(char **v, char *key)
{
	int i;

	for(i = 0; v[i] != NULL; i++)
		if(strcmp(v[i], key) == 0)
			return v[i];
	return NULL;
}
